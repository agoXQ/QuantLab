package tests

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	domexec "github.com/agoXQ/QuantLab/app/backtest/domain/executor"
	dommarket "github.com/agoXQ/QuantLab/app/backtest/domain/marketdata"
	backteststrategy "github.com/agoXQ/QuantLab/app/backtest/infrastructure/strategy"
	formula "github.com/agoXQ/QuantLab/app/formula/application/formula"
	"github.com/agoXQ/QuantLab/app/formula/domain/library"
	"github.com/agoXQ/QuantLab/app/formula/infrastructure/dataport"
	"github.com/agoXQ/QuantLab/app/formula/infrastructure/evaluator"
	"github.com/agoXQ/QuantLab/app/formula/infrastructure/indicators"
	librarypg "github.com/agoXQ/QuantLab/app/formula/infrastructure/library/postgres"
	vars "github.com/agoXQ/QuantLab/app/formula/infrastructure/variable"
	"github.com/agoXQ/QuantLab/app/market/domain/dataversion"
	"github.com/agoXQ/QuantLab/app/market/domain/marketbar"
	"github.com/agoXQ/QuantLab/app/market/domain/security"
	"github.com/agoXQ/QuantLab/app/market/domain/valueobject"
	"github.com/agoXQ/QuantLab/app/market/infrastructure/postgres"
	marketingest "github.com/agoXQ/QuantLab/app/market/infrastructure/postgres/market_ingest"
	_ "github.com/lib/pq"
)

func TestPostgres_TDXCrossSectionSnapshotAndCancellation(t *testing.T) {
	dsn := os.Getenv("CROSS_SECTION_TEST_DSN")
	if dsn == "" {
		t.Skip("set CROSS_SECTION_TEST_DSN to a disposable database")
	}
	ctx := context.Background()
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(5)
	if err := librarypg.EnsureSchema(ctx, db); err != nil {
		t.Fatal(err)
	}
	if err := postgres.EnsureSchema(ctx, db); err != nil {
		t.Fatal(err)
	}
	store, err := marketingest.Open(ctx, db, marketingest.DailySource)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	var first time.Time
	var n int
	if err := db.QueryRowContext(ctx, `SELECT COALESCE(min(trade_date),DATE '2025-05-26')-15,count(*) FROM market_ingest.daily_revision`).Scan(&first, &n); err != nil {
		t.Fatal(err)
	}
	second := first.AddDate(0, 0, 1)
	third := first.AddDate(0, 0, 2)
	codeA, codeB := "000001", "600001"
	a, b := codeA+".SZ", codeB+".SH"
	sector := "880101.TDX"
	version := "cross-" + strconv.Itoa(n+1)
	if err := postgres.NewDataVersionRepository(db).Create(ctx, &dataversion.DataVersion{Version: version, CreatedAt: first}); err != nil {
		t.Fatal(err)
	}
	securityRepo := postgres.NewSecurityRepository(db)
	if err := securityRepo.BulkUpsert(ctx, []*security.Security{
		{StockCode: codeA, StockName: "深市", Exchange: "SZSE", Market: valueobject.MarketCN, AssetType: valueobject.AssetTypeStock, ListingDate: first, Status: valueobject.StatusListed},
		{StockCode: codeB, StockName: "沪市", Exchange: "SSE", Market: valueobject.MarketCN, AssetType: valueobject.AssetTypeStock, ListingDate: first, Status: valueobject.StatusListed},
	}); err != nil {
		t.Fatal(err)
	}
	quotes := postgres.NewMarketBarRepository(db)
	var bars []*marketbar.MarketBar
	for i, day := range []time.Time{first, second, third} {
		bars = append(bars, &marketbar.MarketBar{StockCode: codeA, TradeDate: day, Period: valueobject.PeriodDay, Open: 10, High: 21, Low: 9, Close: float64(10 + i), Volume: 1500, Amount: 15000, AdjFactor: 1, DataVersion: version})
		if i != 1 {
			bars = append(bars, &marketbar.MarketBar{StockCode: codeB, TradeDate: day, Period: valueobject.PeriodDay, Open: 30, High: 41, Low: 29, Close: float64(30 + i), Volume: 2500, Amount: 25000, AdjFactor: 1, DataVersion: version})
		}
		save := func(dataset string, values ...map[string]any) {
			t.Helper()
			if err := store.SaveWithVisibility(ctx, dataset, day, day.Add(8*time.Hour), values); err != nil {
				t.Fatal(err)
			}
		}
		save("tdx_index", map[string]any{"ts_code": sector, "name": "动态样本", "idx_type": "概念板块", "idx_count": 2})
		save("tdx_member", map[string]any{"ts_code": sector, "con_code": a}, map[string]any{"ts_code": sector, "con_code": b})
		save("tdx_daily", map[string]any{"ts_code": sector, "open": 100, "high": 105, "low": 95, "close": 103, "vol": 100, "amount": 123})
		save("daily_basic", map[string]any{"ts_code": a, "total_share": 2}, map[string]any{"ts_code": b, "total_share": 1})
	}
	if err := quotes.BulkUpsert(ctx, bars); err != nil {
		t.Fatal(err)
	}
	snapshot, err := marketingest.LatestSnapshot(ctx, db, marketingest.DailySource)
	if err != nil {
		t.Fatal(err)
	}
	port, err := dataport.NewRepository(dataport.RepositoryConfig{Bars: quotes, Securities: securityRepo, Factors: postgres.NewFactorRepository(db), DailyFieldsDB: db})
	if err != nil {
		t.Fatal(err)
	}
	repo := librarypg.NewRepository(db)
	owner := int64(100 + n)
	name := fmt.Sprintf("双输出%d", n)
	saved := saveIndicator(t, repo, owner, name, "隐藏:=C*10; 一线:C; 二线:C*2", true, time.Now())
	revision, err := repo.LatestIndicatorRevision(ctx)
	if err != nil {
		t.Fatal(err)
	}
	// An uncommitted edit must be excluded from a task's pinned library.
	write, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := write.ExecContext(ctx, `UPDATE saved_formula SET expression='一线:C; 二线:C*3' WHERE id=$1`, saved.ID); err != nil {
		_ = write.Rollback()
		t.Fatal(err)
	}
	during, err := repo.LatestIndicatorRevision(ctx)
	if err != nil || during != revision {
		_ = write.Rollback()
		t.Fatalf("uncommitted version leaked: %s (%v)", during, err)
	}
	if err := write.Commit(); err != nil {
		t.Fatal(err)
	}

	engine := formula.WithDailyFieldsCapabilities(newService())
	svc := formula.NewEvaluatorServiceWithIndicators(engine, evaluator.New(indicators.NewLibrary(), vars.NewRegistry()), repo)
	req := formula.EvaluateRequest{OwnerID: owner, FormulaProfile: "tdx_daily_v1", Universe: []string{codeA}, AsOfDate: third,
		DataVersion: version, LookbackBars: 8, DataPort: port, DailySnapshotID: strconv.FormatInt(snapshot, 10), IndicatorRevision: revision}
	evaluate := func(expr, code string, want float64, pinned string) {
		t.Helper()
		input := req
		input.Formula, input.Universe, input.IndicatorRevision = expr, []string{code}, pinned
		result, err := svc.Evaluate(ctx, input)
		if err != nil || result == nil || result.Result.Values == nil || len(result.Result.Values.Values) != 1 ||
			result.Result.Values.Values[0] != want {
			t.Fatalf("%s %s = %+v, want %g (%v)", expr, pinned, result, want, err)
		}
	}
	ref := fmt.Sprintf("CALCSTOCKINDEX('SH600001','%s',2)", name)
	evaluate(ref, codeA, 64, revision)
	evaluate(ref, codeA, 96, "")
	evaluate(fmt.Sprintf("CALCSTOCKINDEX('880101','%s',1)", name), codeA, 103, revision)
	evaluate(fmt.Sprintf("INSUM('GN.动态样本','%s',2,0)", name), codeA, 88, revision)
	evaluate("HORCALC('GN.动态样本',103,2,0)", codeA, 56.0/3, revision)
	evaluate("HORCALC('GN.动态样本',104,0,2)", codeA, 40, revision)
	evaluate("REF(HORCALC('GN.动态样本',103,0,2),1)", codeA, 11, revision)

	exec := backteststrategy.NewFormulaExecutor(svc, port)
	for _, tc := range []struct {
		rev  string
		want int
	}{{revision, 0}, {"", 1}} {
		run, err := exec.Execute(ctx, domexec.Request{OwnerID: owner, IndicatorRevision: tc.rev, Formula: ref + ">80",
			FormulaProfile: "tdx_daily_v1", Universe: []string{codeA}, AsOfDate: third, DataVersion: version, LookbackBars: 8,
			DailySnapshotID: req.DailySnapshotID, Bars: map[string][]dommarket.Bar{codeA: {{TradeDate: third, Close: 12}}}})
		if err != nil || run == nil || len(run.Signals) != tc.want {
			t.Fatalf("external stock replay: got %+v want %d (%v)", run, tc.want, err)
		}
	}
	saved.Visibility = library.VisibilityPrivate
	saved.Expression = "一线:C; 二线:C*3"
	saved.UpdatedAt = time.Now()
	if err := repo.Update(ctx, saved); err != nil {
		t.Fatal(err)
	}
	privateReq := req
	privateReq.OwnerID, privateReq.Formula = owner+1, ref
	if _, err := svc.Evaluate(ctx, privateReq); err == nil || !strings.Contains(err.Error(), "不存在或不可用") {
		t.Fatalf("private indicator was accessible through a prior public revision: %v", err)
	}

	lock, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Rollback()
	if _, err := lock.ExecContext(ctx, `LOCK TABLE market_ingest.daily_revision_row IN ACCESS EXCLUSIVE MODE`); err != nil {
		t.Fatal(err)
	}
	waitCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	req.Formula = "HORCALC('GN.动态样本',103,0,2)"
	done := make(chan error, 1)
	go func() { _, err := svc.Evaluate(waitCtx, req); done <- err }()
	bound := time.Now().Add(time.Second)
	wasBlocked := false
	for time.Now().Before(bound) {
		var pending bool
		if err := db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM pg_stat_activity WHERE wait_event_type='Lock' AND query LIKE '%board_names AS MATERIALIZED%')`).Scan(&pending); err != nil {
			t.Fatal(err)
		}
		if pending {
			wasBlocked = true
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if !wasBlocked {
		t.Fatal("board query did not block on the test lock")
	}
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("query cancellation returned %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("in-flight PostgreSQL query did not cancel before lock release")
	}
}
