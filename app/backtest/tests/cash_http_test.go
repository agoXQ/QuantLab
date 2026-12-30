//go:build integration

package tests

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"github.com/agoXQ/QuantLab/pkg/replaydata"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	app "github.com/agoXQ/QuantLab/app/backtest/application/backtest"
	job "github.com/agoXQ/QuantLab/app/backtest/domain/backtestjob"
	md "github.com/agoXQ/QuantLab/app/backtest/domain/marketdata"
	vo "github.com/agoXQ/QuantLab/app/backtest/domain/valueobject"
	queue "github.com/agoXQ/QuantLab/app/backtest/infrastructure/queue/memory"
	pg "github.com/agoXQ/QuantLab/app/backtest/infrastructure/repository/postgres"
	"github.com/agoXQ/QuantLab/app/backtest/internal/server"
	"github.com/agoXQ/QuantLab/app/backtest/internal/svc"
	"github.com/agoXQ/QuantLab/app/backtest/migrations"
	bt "github.com/agoXQ/QuantLab/app/backtest/pb"
	"github.com/agoXQ/QuantLab/app/gateway/interfaces/handler"
	"github.com/google/uuid"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/test/bufconn"
)

// Use two real sessions. Only the isolated schema and synthetic identity
// are writable. The local queue delivers twice. No production service is involved.
func TestCashReportHTTP(t *testing.T) {
	dsn := os.Getenv("QL38_PANEL")
	if dsn == "" {
		t.Skip("isolated real bars required")
	}
	ctx := t.Context()
	admin, e := sql.Open("postgres", dsn)
	check(t, e)
	defer admin.Close()
	name := "report_" + uuid.NewString()[:8]
	_, e = admin.Exec("create schema " + name)
	check(t, e)
	defer admin.Exec("drop schema " + name + " cascade")
	db, e := sql.Open("postgres", dsn+"&search_path="+name)
	check(t, e)
	defer db.Close()
	_, e = db.Exec(migrations.Schema())
	check(t, e)
	f := newFixture(t)
	const code = "002508"
	var bars []md.Bar
	var dates []time.Time
	for _, d := range []string{"2024-01-10", "2024-01-11"} {
		b := md.Bar{StockCode: code}
		check(t, admin.QueryRow("select d,o,h,l,c,v,a from bars where code=$1 and d=$2", code, d).Scan(&b.TradeDate, &b.Open, &b.High, &b.Low, &b.Close, &b.Volume, &b.Amount))
		bars = append(bars, b)
		dates = append(dates, b.TradeDate)
	}
	if bars[0].Close != 21.22 || bars[1].Open != 21.22 {
		t.Fatal("different data version")
	}
	f.provider.SetBars(code, bars)
	f.provider.SetCalendar(dates)
	deps := f.deps
	deps.Jobs = pg.NewJobRepository(db)
	deps.Orders = pg.NewOrderRepository(db)
	deps.Trades = pg.NewTradeRepository(db)
	deps.Portfolios = pg.NewPortfolioRepository(db)
	deps.Reports = pg.NewReportRepository(db)
	deps.Explains = pg.NewExplainRepository(db)
	q := queue.New(2)
	defer q.Close()
	deps.Queue = q
	service := app.NewService(deps)
	j := &job.BacktestJob{UserID: 7, Formula: "ABS(C)", FormulaProfile: "tdx_daily_v1", Universe: []string{code}, DataVersion: "2026.06.18.135738", InitialCapital: 1e6, Status: vo.JobStatusCreated, CreatedAt: f.clock, Range: vo.DateRange{Start: dates[0], End: dates[1]}, Config: job.Config{SettlementVersion: "cash_v1", RebalanceFrequency: vo.RebalanceMonthly, ExecutionMode: vo.ExecutionModeRebalance, MaxPositionCount: 1, MinCommission: 5, CommissionRate: .0003, SlippageRate: .001}}
	original := *j
	check(t, deps.Jobs.Create(ctx, j))
	queued, e := service.Submit(ctx, j.ID)
	check(t, e)
	if queued.Status != vo.JobStatusQueued {
		t.Fatal("not queued")
	}
	task, e := q.Dequeue(ctx)
	check(t, e)
	if task.ID != j.ID {
		t.Fatal("wrong job")
	}
	check(t, service.RunQueued(ctx, task.ID))
	check(t, service.RunQueued(ctx, task.ID))
	finished, e := service.Get(ctx, j.ID)
	check(t, e)
	if finished.Status != vo.JobStatusCompleted {
		t.Fatal("worker did not complete", finished.Status)
	}
	r, e := service.Run(ctx, j.ID)
	check(t, e)
	if len(r.Orders) != 1 || len(r.Snapshots) != 2 || len(r.Trades) != 1 || r.Trades[0].Quantity != 47000 || r.Orders[0].Quantity != 47100 {
		t.Fatal("expected reduction", len(r.Trades))
	}
	// A later opening print can change the fill, never the earlier plan.
	// This counterfactual is isolated from both the source and the web result.
	changed := append([]md.Bar(nil), bars...)
	changed[1].Open = 22
	changed[1].High = max(changed[1].High, 22)
	f.provider.SetBars(code, changed)
	altered := original
	altered.DataVersion = "perturbed-open"
	check(t, deps.Jobs.Create(ctx, &altered))
	alt, e := service.Run(ctx, altered.ID)
	check(t, e)
	if len(alt.Orders) != 1 || len(alt.Trades) != 1 || alt.Trades[0].Quantity >= r.Trades[0].Quantity || alt.Orders[0].Quantity != r.Orders[0].Quantity || alt.Snapshots[0].TotalAsset != r.Snapshots[0].TotalAsset {
		t.Fatal("future price changed decision or failed to change fill")
	}
	f.provider.SetBars(code, bars)
	// Simulate loss of the final acknowledgement and restart. No second fill.
	restarted := app.NewService(deps)
	replay, e := restarted.Run(ctx, j.ID)
	check(t, e)
	if len(replay.Trades) != 1 || replay.Trades[0].Quantity != 47000 || replay.Trades[0].OrderID != r.Trades[0].OrderID {
		t.Fatal("replayed completed order")
	}
	client := gatewayClient(t, deps, db)
	path := fmt.Sprintf("/api/v1/backtests/%d", j.ID)
	for _, owner := range []int64{8, 7} {
		web := httptest.NewServer(handler.ResearchFixture(client, owner))
		defer web.Close()
		res, e := http.Get(web.URL + path + "/orders")
		check(t, e)
		var out struct {
			Code int
			Data struct {
				Items []struct {
					Quantity   int
					Filled     int `json:"filled_qty"`
					Settlement struct {
						Version string
						Cash    string `json:"cash_after"`
					}
				}
			}
		}
		check(t, json.NewDecoder(res.Body).Decode(&out))
		res.Body.Close()
		if owner == 8 {
			if out.Code == 0 || len(out.Data.Items) > 0 {
				t.Fatal("foreign order access")
			}
			continue
		}
		if out.Code != 0 || len(out.Data.Items) != 1 {
			t.Fatal("orders read", res.StatusCode, out.Code)
		}
		o := out.Data.Items[0]
		if o.Quantity != 47100 || o.Filled != 47000 || o.Settlement.Version != "cash_v1" || o.Settlement.Cash == "" {
			t.Fatal("settlement lost", o)
		}
		if root := os.Getenv("QL_REPORT_BROWSER"); root != "" {
			cmd := exec.CommandContext(ctx, "node", "scripts/settlement.live.mjs", web.URL, fmt.Sprint(j.ID), o.Settlement.Cash)
			cmd.Dir = root
			b, e := cmd.CombinedOutput()
			if e != nil {
				t.Fatalf("browser %v %s", e, b)
			}
		}
	}
}

func gatewayClient(t *testing.T, deps app.Dependencies, db *sql.DB) bt.BacktestServiceClient {
	t.Helper()
	srv := grpc.NewServer()
	bt.RegisterBacktestServiceServer(srv, server.NewBacktestServiceServer(&svc.ServiceContext{BacktestSvc: app.NewService(deps), DB: db}))
	lis := bufconn.Listen(1 << 20)
	go srv.Serve(lis)
	t.Cleanup(srv.Stop)
	conn, e := grpc.NewClient("passthrough:///internal", grpc.WithContextDialer(func(context.Context, string) (net.Conn, error) { return lis.Dial() }), grpc.WithTransportCredentials(insecure.NewCredentials()))
	check(t, e)
	t.Cleanup(func() { conn.Close() })
	client := bt.NewBacktestServiceClient(conn)

	return client
}

// SQL, worker, RPC and gateway use a real local stack. Only the bars, user
// and session boundary are fixtures.
func TestDelistingHTTP(t *testing.T) {
	dsn := os.Getenv("QL_TEST_PG")
	if dsn == "" {
		t.Skip("requires disposable PG")
	}
	ctx := t.Context()
	admin, e := sql.Open("postgres", dsn)
	check(t, e)
	defer admin.Close()
	name := "report_" + uuid.NewString()[:8]
	_, e = admin.Exec("create schema " + name)
	check(t, e)
	defer admin.Exec("drop schema " + name + " cascade")
	db, e := sql.Open("postgres", dsn+"&search_path="+name)
	check(t, e)
	defer db.Close()
	_, e = db.Exec(migrations.Schema())
	check(t, e)
	f := newFixture(t)

	dates := daily(time.Date(2024, 1, 2, 0, 0, 0, 0, time.UTC), 5)
	f.provider.SetCalendar(dates)
	for _, code := range []string{"000001", "000002"} {
		bars := linearBars(dates, 20, 0.1)
		if code == "000001" {
			bars = linearBars(dates[:2], 10, 0.1)
		}
		f.provider.SetBars(code, bars)
		f.formula.SetBars(code, formulaBars(bars))
	}
	deps := f.deps
	deps.Jobs = pg.NewJobRepository(db)
	deps.Orders = pg.NewOrderRepository(db)
	deps.Trades = pg.NewTradeRepository(db)
	deps.Portfolios = pg.NewPortfolioRepository(db)
	deps.Reports = pg.NewReportRepository(db)
	deps.Explains = pg.NewExplainRepository(db)
	q := queue.New(2)
	defer q.Close()
	deps.Queue = q
	service := app.NewService(deps)

	web := httptest.NewServer(handler.ResearchFixture(gatewayClient(t, deps, db), 7))
	defer web.Close()
	for _, research := range []bool{false, true} {
		j := &job.BacktestJob{UserID: 7, Formula: "C<15", FormulaProfile: "tdx_daily_v1", Universe: []string{"000001", "000002"}, InitialCapital: 100000, CreatedAt: f.clock, Status: vo.JobStatusCreated, Range: vo.DateRange{Start: dates[0], End: dates[4]}, Config: job.DefaultConfig()}
		j.Config.ExecutionMode = vo.ExecutionModeTrading
		j.Config.SellRule = "C>10.05"
		j.Config.SettlementVersion = "cash_v1"
		j.Config.MaxPositionCount = 1
		j.Config.Sessions = &replaydata.Sessions{Delisting: map[string]string{"000001": "2024-01-04"}}
		if research {
			j.Config.Sample = &job.SampleSelection{RequestedCount: 2}
		}
		check(t, deps.Jobs.Create(ctx, j))
		_, e := service.Submit(ctx, j.ID)
		check(t, e)
		task, e := q.Dequeue(ctx)
		check(t, e)
		err := service.RunQueued(ctx, task.ID)
		saved, e := service.Get(ctx, j.ID)
		check(t, e)
		if research {
			check(t, err)
			r, e := service.Run(ctx, j.ID)
			check(t, e)
			if len(r.Trades) != 1 || len(r.Snapshots) != 5 || r.Snapshots[2].TotalAsset != r.Snapshots[1].Cash || len(r.Orders) != 2 || r.Orders[1].Reason != "delisted" {
				t.Fatalf("unexpected research ledger %d %d %d", len(r.Trades), len(r.Snapshots), len(r.Orders))
			}
			continue
		}
		if err == nil || saved.Status != "FAILED" || saved.ErrorMessage != "DELISTED_HOLDING" {
			t.Fatal("unexpected status", saved.Status, saved.ErrorMessage, err)
		}
		if _, err := service.Retry(ctx, j.ID); err == nil {
			t.Fatal("accepted unchanged retry")
		}
		res, e := http.Get(fmt.Sprintf("%s/api/v1/backtests/%d", web.URL, j.ID))
		check(t, e)
		var out struct {
			Data struct {
				Job struct {
					Message string `json:"error_message"`
					Code    string `json:"error_code"`
				}
			}
		}
		check(t, json.NewDecoder(res.Body).Decode(&out))
		res.Body.Close()
		if out.Data.Job.Code != "DELISTED_HOLDING" || !strings.Contains(out.Data.Job.Message, "持仓证券已退市") {
			t.Fatalf("lost public reason %+v", out)
		}
		if root := os.Getenv("QL_REPORT_BROWSER"); root != "" {
			cmd := exec.CommandContext(ctx, "node", "scripts/settlement.live.mjs", web.URL, fmt.Sprint(j.ID), "delisted")
			cmd.Dir = root
			if out, e := cmd.CombinedOutput(); e != nil {
				t.Fatalf("browser %v %s", e, out)
			}
		}
	}
}
