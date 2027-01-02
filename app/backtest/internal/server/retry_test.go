package server

import (
	"database/sql"
	"encoding/json"
	"github.com/agoXQ/QuantLab/app/backtest/internal/svc"
	marketpg "github.com/agoXQ/QuantLab/app/market/infrastructure/postgres"
	"github.com/agoXQ/QuantLab/pkg/privatecommand"
	"google.golang.org/grpc/metadata"
	"strings"
	"testing"
	"time"

	job "github.com/agoXQ/QuantLab/app/backtest/domain/backtestjob"
	vo "github.com/agoXQ/QuantLab/app/backtest/domain/valueobject"
	store "github.com/agoXQ/QuantLab/app/backtest/infrastructure/frozen"
	"github.com/agoXQ/QuantLab/app/backtest/pb"
	"github.com/google/uuid"
)

// A real format-2 input exercises both the original sealed-preview protocol
// and retry verification. The single connection catches a nested pool read.
func retryFixture(t *testing.T, activated bool) (*sql.DB, func(string, ...any), *pb.ResearchPreview, *pb.PreflightResult) {
	t.Helper()
	db, run := previewDatabase(t)
	run(`CREATE TEMP TABLE market_bar(stock_code text,trade_date date,period text,data_version text,open_price numeric,high_price numeric,low_price numeric,close_price numeric,volume bigint,amount numeric);
 CREATE TEMP TABLE trading_calendar(trade_date date,is_open boolean);
 INSERT INTO trading_calendar VALUES('2025-01-02',true);
 INSERT INTO market_bar VALUES('000001','2025-01-02','day','v',10,10,10,10,20,200);
 INSERT INTO backtest_job(id,user_id,formula,universe,initial_capital,start_date,end_date,status) VALUES(57,7,'x','{000001}',100,'2025-01-02','2025-01-02','FAILED')`)
	q := &pb.ResearchPreview{ClientId: "c", GrantId: uuid.NewString(), RetryOfJobId: 57, StrategyId: 1, VersionId: 2, Start: "2025-01-02", End: "2025-01-02"}
	d, _ := vo.ParseDate(q.Start)
	j := &job.BacktestJob{UserID: 7, StrategyID: 1, VersionID: 2, Universe: []string{"000001"}, DataVersion: "v", Range: vo.DateRange{Start: d, End: d}, Config: job.Config{WarmupStart: q.Start, CoverageDigest: "cov", Adjustment: "none"}}
	ctx := t.Context()
	tx, e := db.BeginTx(ctx, nil)
	if e != nil {
		t.Fatal(e)
	}
	defer tx.Rollback()
	id := uuid.NewString()
	if e = (store.Store{DB: db}).Capture(ctx, tx, tx, j, id); e != nil {
		t.Fatal(e)
	}
	body, e := json.Marshal(map[string]string{"snapshot_id": j.Config.SnapshotID})
	if e != nil {
		t.Fatal(e)
	}
	r, e := sealPreview(ctx, tx, 7, q, id, frozen{j, "cov", "v", engine, body})
	if e != nil {
		t.Fatal(e)
	}
	run("UPDATE replay_ref SET kind='job', subject_id='57' WHERE subject_id=$1", id)
	cmd := uuid.NewString()
	action, delivery := "create", 0
	if activated {
		action, delivery = "backtest_run", 2
		recordProjection(&j.Config)
		cfg, err := json.Marshal(j.Config)
		if err != nil {
			t.Fatal(err)
		}
		run("UPDATE backtest_job SET config=$1 WHERE id=57", string(cfg))
	}
	run("UPDATE backtest_preflight SET command_id=$1,delivery=$2", cmd, delivery)
	run("INSERT INTO backtest_command_receipt(command_id,owner_id,fingerprint,job_id,job_status,reason,action) VALUES($1,7,'x',57,'QUEUED','',$2)", cmd, action)
	return db, run, q, r
}

func TestOriginalVersionRetry(t *testing.T) {
	db, run, q, r := retryFixture(t, false)
	ctx := t.Context()
	next, e := retryPreview(ctx, db, db, 7, q, "v")
	if e != nil || next.PreviewId == "" || next.PreviewId == r.PreviewId || next.Digest == r.Digest || !strings.Contains(next.SummaryJson, `"retry_of_job_id":"57"`) {
		t.Fatal(next, e)
	}
	for _, owner := range []int64{8, 7} {
		if owner == 7 {
			run("update backtest_job set status='COMPLETED'")
		}
		if r, e := retryPreview(ctx, db, db, owner, q, "v"); e != nil || r.PreviewId != "" {
			t.Fatal(r, e)
		}
	}
}

func TestPhaseOneStalePreview(t *testing.T) { rejectChangedPreview(t, false) }
func TestWithdrawnPreview(t *testing.T)     { rejectChangedPreview(t, true) }
func rejectChangedPreview(t *testing.T, changedInputs bool) {
	db, _ := previewDatabase(t)
	t.Setenv("MCP_BACKTEST_SECRET", strings.Repeat("x", 32))
	ctx := t.Context()
	q := &pb.ResearchPreview{ClientId: "c", GrantId: uuid.NewString()}
	d, _ := vo.ParseDate("2025-01-02")
	j := &job.BacktestJob{UserID: 7, StrategyID: 1, VersionID: 2, Range: vo.DateRange{Start: d, End: d}, Formula: "WMA(C,5)>0", FormulaProfile: "tdx_daily_v1", Universe: []string{"000001"}, InitialCapital: 100000, Config: job.Config{SnapshotFormat: 2, SnapshotID: "A", Adjustment: svc.Adjustment(""), DependencyDigest: "obsolete", SettlementVersion: "cash_v1"}}
	market, create := previewDatabase(t)
	create("create temp table security(id bigint,stock_code text,listing_date date,delisting_date date,backtest_excluded boolean not null default false);")
	sc := &svc.ServiceContext{DB: db, MarketDataDB: market}
	if changedInputs {
		if _, reason := svc.PrepareResearch(ctx, j, ""); reason != "" {
			t.Fatal(reason)
		}
		j.DataVersion = "prices"
		if _, err := market.Exec(`create temp table trading_calendar(trade_date date,is_open bool);
 insert into trading_calendar select date '2025-01-02'-i,true from generate_series(0,9)i;
 insert into security values(1,'000001','2020-01-01',null);
 create temp table market_bar(stock_code text,trade_date date,period text,data_version text,open_price numeric,high_price numeric,low_price numeric,close_price numeric,volume bigint,amount numeric,adj_factor numeric);
 insert into market_bar select '000001',trade_date,'day','prices',9,11,8,10,100,1000,1 from trading_calendar`); err != nil {
			t.Fatal(err)
		}
		view, err := market.Begin()
		if err != nil {
			t.Fatal(err)
		}
		cov, err := marketpg.PreviewInView(ctx, market, view, svc.Coverage(j), true)
		view.Rollback()
		if err != nil || !cov.Ready {
			t.Fatal(cov, err)
		}
		j.Config.CoverageDigest, j.Config.WarmupStart, j.Config.Sessions = cov.Fingerprint, cov.WarmupStart, cov.SessionsProof
		if ok, err := recheckPreview(ctx, sc, j); err != nil || !ok {
			t.Fatal("unchanged", err)
		}
	}
	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	r, err := sealPreview(ctx, tx, 7, q, uuid.NewString(), frozen{j, j.Config.CoverageDigest, "v", engine, json.RawMessage("{}")})
	if err != nil {
		t.Fatal(err)
	}
	// Use the same clock as the database's preview validity window.
	var accepted time.Time
	if err := db.QueryRowContext(ctx, "select clock_timestamp()").Scan(&accepted); err != nil {
		t.Fatal(err)
	}
	cmd := &pb.ResearchCommand{Action: "backtest_run", CommandId: uuid.NewString(), ClientId: q.ClientId, GrantId: q.GrantId, Digest: r.Digest, PreviewId: r.PreviewId, AcceptedMs: accepted.UnixMilli()}
	md, _ := metadata.FromOutgoingContext(privatecommand.Sign(ctx, 7, cmd))
	if changedInputs {
		if _, err := market.Exec("delete from market_bar where trade_date='2025-01-01'"); err != nil {
			t.Fatal(err)
		}
	}
	server := NewBacktestServiceServer(sc)
	for i := 0; i < 2; i++ {
		receipt, err := server.CreateFromPreview(metadata.NewIncomingContext(ctx, md), cmd)
		if err != nil || receipt.State != "rejected" || receipt.Reason != "PREVIEW_CHANGED" || receipt.JobId != 0 {
			t.Fatalf("attempt %d: %v %v", i, receipt, err)
		}
	}
	var jobs, receipts int
	if err := db.QueryRow("SELECT (SELECT count(*) FROM backtest_job), count(*) FROM backtest_command_receipt").Scan(&jobs, &receipts); err != nil || jobs != 0 || receipts != 1 {
		t.Fatal(jobs, receipts, err)
	}
}

func TestFrozenDelistingDate(t *testing.T) {
	db, _ := previewDatabase(t)
	_, e := db.Exec(`create temp table trading_calendar(trade_date date,is_open bool);
 insert into trading_calendar select date '2025-01-02'+i,true from generate_series(0,3)i;
 create temp table security(id bigint,stock_code text,listing_date date,delisting_date date);
 insert into security values(1,'000001','2020-01-01','2025-01-04'),(2,'000002','2020-01-01','2025-01-06');
 create temp table market_bar(stock_code text,trade_date date,period text,data_version text,open_price numeric,high_price numeric,low_price numeric,close_price numeric,volume bigint,amount numeric,adj_factor numeric);
 insert into market_bar select stock_code,trade_date,'day','prices',9,11,8,10,100,1000,1 from trading_calendar,security where trade_date<delisting_date`)
	if e != nil {
		t.Fatal(e)
	}
	a, _ := vo.ParseDate("2025-01-02")
	b, _ := vo.ParseDate("2025-01-05")
	j := &job.BacktestJob{DataVersion: "prices", Universe: []string{"000001", "000002"}, Range: vo.DateRange{Start: a, End: b}}
	for _, strict := range []bool{true, false} {
		tx, e := db.Begin()
		if e != nil {
			t.Fatal(e)
		}
		cov, e := marketpg.PreviewInView(t.Context(), db, tx, svc.Coverage(j), strict)
		tx.Rollback()
		if e != nil || !cov.Ready || cov.SessionsProof == nil || cov.SessionsProof.Delisting["000001"] != "2025-01-04" || len(cov.SessionsProof.Delisting) != 1 {
			t.Fatalf("missing or out-of-window delisting: %v %v", cov, e)
		}
	}
}
