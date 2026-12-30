package tests

import (
	"context"
	"database/sql"
	"fmt"
	"math"
	"os"
	"reflect"
	"strconv"
	"testing"
	"time"

	domexec "github.com/agoXQ/QuantLab/app/backtest/domain/executor"
	dommarket "github.com/agoXQ/QuantLab/app/backtest/domain/marketdata"
	backteststrategy "github.com/agoXQ/QuantLab/app/backtest/infrastructure/strategy"
	formula "github.com/agoXQ/QuantLab/app/formula/application/formula"
	domainEval "github.com/agoXQ/QuantLab/app/formula/domain/evaluator"
	"github.com/agoXQ/QuantLab/app/formula/domain/series"
	"github.com/agoXQ/QuantLab/app/formula/infrastructure/dataport"
	"github.com/agoXQ/QuantLab/app/formula/infrastructure/evaluator"
	"github.com/agoXQ/QuantLab/app/formula/infrastructure/indicators"
	vars "github.com/agoXQ/QuantLab/app/formula/infrastructure/variable"
	"github.com/agoXQ/QuantLab/app/market/infrastructure/postgres"
	marketingest "github.com/agoXQ/QuantLab/app/market/infrastructure/postgres/market_ingest"
	_ "github.com/lib/pq"
)

func TestTDXSecurityIdentity(t *testing.T) {
	engine := formula.WithDailyFieldsCapabilities(newService())
	svc := formula.NewEvaluatorService(engine, evaluator.New(indicators.NewLibrary(), vars.NewRegistry()))
	for _, expr := range []string{"CODE", "CODE()", "STKNAME", "STKNAME()", "CODELIKE('000')", "NAMELIKE('ST')", "NAMEINCLUDE('银行')", "GETNAMEOFCODE(0,'000001')"} {
		t.Run(expr, func(t *testing.T) {
			req := formula.EvaluateRequest{Formula: expr, FormulaProfile: "tdx_daily_v1", Universe: []string{"000001.SZ"}, AsOfDate: time.Date(2025, 1, 6, 0, 0, 0, 0, time.UTC), DataPort: dataport.NewInMemory()}
			result, err := svc.Evaluate(context.Background(), req)
			if err != nil || result == nil {
				t.Fatalf("compatible evaluation failed: %v", err)
			}
			req.FormulaProfile = "quantlab_v1"
			if _, err := svc.Evaluate(context.Background(), req); err == nil {
				t.Fatal("the legacy profile accepted a new security expression")
			}
		})
	}
}

// It supplies the canonical price axis independently of the supplementary market database.
type securityTestPort struct {
	*dataport.RepositoryDataPort
	prices *dataport.InMemory
}

func (p securityTestPort) LoadBars(ctx context.Context, req domainEval.BarsRequest) (map[string][]series.Bar, error) {
	return p.prices.LoadBars(ctx, req)
}

func TestPostgres_TDXSecurityHistoryAndST(t *testing.T) {
	dsn := os.Getenv("SECURITY_HISTORY_TEST_DSN")
	if dsn == "" {
		t.Skip("set SECURITY_HISTORY_TEST_DSN to a disposable database")
	}
	ctx := context.Background()
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	store, err := marketingest.Open(ctx, db, marketingest.DailySource)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	if _, err := db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS security(stock_code text PRIMARY KEY,exchange text,asset_type text)`); err != nil {
		t.Fatal(err)
	}
	// Use unused announcement partitions so a second test run against the same database remains independent.
	var d0 time.Time
	var previousRuns int
	if err := db.QueryRowContext(ctx, `SELECT COALESCE(min(trade_date),DATE '2025-01-06')-32, count(*)
			FROM market_ingest.daily_revision WHERE dataset='namechange'`).Scan(&d0, &previousRuns); err != nil {
		t.Fatal(err)
	}
	d1, d2, d3 := d0.AddDate(0, 0, 1), d0.AddDate(0, 0, 2), d0.AddDate(0, 0, 3)
	d4 := d0.AddDate(0, 0, 4)
	oldAnnouncement := d0.AddDate(0, 0, -1)
	symbol := fmt.Sprintf("%06d", 1+previousRuns)
	sz, sh := symbol+".SZ", symbol+".SH"
	event := func(code, name string, start time.Time, end any, ann time.Time) map[string]any {
		return map[string]any{"ts_code": code, "name": name, "start_date": start.Format(time.DateOnly), "end_date": end, "ann_date": ann.Format(time.DateOnly)}
	}
	publish := func(day time.Time, rows ...map[string]any) {
		t.Helper()
		if err := store.SaveNameHistory(ctx, day, day, map[string][]map[string]any{day.Format(time.DateOnly): rows}); err != nil {
			t.Fatal(err)
		}
	}
	frontier := func() string {
		t.Helper()
		id, err := marketingest.LatestSnapshot(ctx, db, marketingest.DailySource)
		if err != nil {
			t.Fatal(err)
		}
		return strconv.FormatInt(id, 10)
	}
	publish(oldAnnouncement,
		event(sz, "深市旧名", oldAnnouncement, d1.Format(time.DateOnly), oldAnnouncement),
		event(sh, "沪市同号", oldAnnouncement, nil, oldAnnouncement))
	pinned := frontier()
	publish(d1, event(sz, "ST深市新名", d2, d2.Format(time.DateOnly), d1))
	publish(d4, event(sz, "深市恢复", d3, nil, d4)) // Announced after the effective date.

	save := func(dataset string, day, visible time.Time, rows ...map[string]any) {
		t.Helper()
		if err := store.SaveWithVisibility(ctx, dataset, day, visible, rows); err != nil {
			t.Fatal(err)
		}
	}
	for _, day := range []time.Time{d0, d1, d2, d3, d4} {
		save("daily", day, day.Add(8*time.Hour),
			map[string]any{"ts_code": sz, "close": 12, "vol": 20},
			map[string]any{"ts_code": sh, "close": 18, "vol": 10})
	}
	save("stock_st", d2, d2.Add(8*time.Hour), map[string]any{"ts_code": sz, "name": "ST深市新名"})
	save("stock_st", d1, d2.Add(9*time.Hour), map[string]any{"ts_code": sh, "name": "ST晚到名单"})

	engine := formula.WithDailyFieldsCapabilities(newService())
	svc := formula.NewEvaluatorService(engine, evaluator.New(indicators.NewLibrary(), vars.NewRegistry()))
	prices := dataport.NewInMemory()
	for _, code := range []string{sz, sh} {
		prices.SetBars(code, mkBars(d0, []float64{11, 12, 13, 14, 15}))
	}
	repo, err := dataport.NewRepository(dataport.RepositoryConfig{
		DailyFieldsDB: db, Bars: postgres.NewMarketBarRepository(db), Factors: postgres.NewFactorRepository(db),
	})
	if err != nil {
		t.Fatal(err)
	}
	port := securityTestPort{RepositoryDataPort: repo, prices: prices}
	for _, tc := range []struct {
		expr, stock, expected, snapshot string
		day                             time.Time
	}{
		{"CODE", sh, symbol, "", d2},
		{"STKNAME", sz, "深市旧名", "", d0},
		{"STKNAME", sh, "沪市同号", "", d2},
		{"STKNAME", sz, "深市旧名", "", d1}, // Announcement without effectiveness.
		{"STKNAME", sz, "ST深市新名", "", d2},
		{"STKNAME", sz, "", pinned, d2},
		{"STKNAME", sz, "", "", d3}, // Effective date without a visible announcement.
		{"STKNAME", sz, "深市恢复", "", d4},
		{"STKNAME", sz, "", "", d4.Add(10 * time.Hour)}, // Same day, before publication.
		{"REF(STKNAME,2)", sz, "深市旧名", "", d2},
		{"REF(STKNAME,1)", sz, "", "", d4}, // New announcement cannot alter the earlier sample.
		{"GETNAMEOFCODE(1,CODE)", sz, "沪市同号", "", d2},
		{fmt.Sprintf("GETNAMEOFCODE(0,'%s')", symbol), sh, "ST深市新名", "", d2},
		{fmt.Sprintf("GETNAMEOFCODE(-1,'%s')", sh), sz, "沪市同号", "", d2},
		{fmt.Sprintf("GETNAMEOFCODE(-1,'%s')", symbol), sz, "", "", d2},
		{fmt.Sprintf("GETNAMEOFCODE(1,'%s')", sz), sz, "", "", d2},
	} {
		req := formula.EvaluateRequest{Formula: tc.expr, FormulaProfile: "tdx_daily_v1", Universe: []string{tc.stock},
			AsOfDate: tc.day, LookbackBars: 8, DailySnapshotID: tc.snapshot, DataPort: port}
		res, err := svc.Evaluate(ctx, req)
		if err != nil || res == nil || (res.Result.StringValues == nil || len(res.Result.StringValues.Values) != 1) {
			t.Fatalf("%s %s %s: missing string result (%v)", tc.expr, tc.stock, tc.day, err)
		}
		got := res.Result.StringValues.Values[0]
		if got.Valid != (tc.expected != "") || got.Text != tc.expected {
			t.Errorf("%s %s %s: got %+v, want %q", tc.expr, tc.stock, tc.day, got, tc.expected)
		}
	}

	req := formula.EvaluateRequest{Formula: fmt.Sprintf("CODELIKE('%s') AND NAMELIKE('ST') AND NAMEINCLUDE('新名') AND DAILY_IS_ST = 1", symbol[:3]),
		FormulaProfile: "tdx_daily_v1", Universe: []string{sh, sz}, AsOfDate: d2, DataPort: port, LookbackBars: 8}
	result, err := svc.Evaluate(ctx, req)
	if err != nil || result.Result.Selection == nil || !reflect.DeepEqual(result.Result.Selection.StockCodes, []string{sz}) {
		t.Fatalf("name-based ST screen did not select just Shenzhen: %+v (%v)", result, err)
	}
	for _, tc := range []struct {
		expr string
		day  time.Time
		want []float64
	}{
		{"DAILY_IS_ST", d2, []float64{0, 1}},
		{"REF(DAILY_IS_ST,1)", d2, []float64{math.NaN(), math.NaN()}},
		{"DAILY_IS_ST", d3, []float64{math.NaN(), math.NaN()}},
	} {
		req.Formula, req.AsOfDate = tc.expr, tc.day
		result, err := svc.Evaluate(ctx, req)
		if err != nil || result == nil || result.Result.Values == nil || len(result.Result.Values.Values) != len(tc.want) {
			t.Fatalf("%s failed to return numeric ST values: %+v (%v)", tc.expr, result, err)
		}
		for i, got := range result.Result.Values.Values {
			if want := tc.want[i]; !(got == want || math.IsNaN(got) && math.IsNaN(want)) {
				t.Errorf("%s: got %v, want %v for %s", tc.expr, got, want, req.Universe[i])
			}
		}
	}

	replay := backteststrategy.NewFormulaExecutor(svc, port)
	for _, tc := range []struct {
		snapshot string
		count    int
	}{{pinned, 0}, {frontier(), 1}} {
		result, err := replay.Execute(ctx, domexec.Request{
			Formula: "NAMELIKE('ST')", FormulaProfile: "tdx_daily_v1", DailySnapshotID: tc.snapshot,
			Universe: []string{sz}, AsOfDate: d2, LookbackBars: 5,
			Bars:         map[string][]dommarket.Bar{sz: {{TradeDate: d1, Close: 12}, {TradeDate: d2, Close: 13}}},
			RuntimeCache: make(map[string]any),
		})
		if err != nil || result == nil || len(result.Signals) != tc.count {
			t.Fatalf("replay snapshot %s: got %+v, want %d signals (%v)", tc.snapshot, result, tc.count, err)
		}
		if tc.count > 0 && (result.Signals[0].StockCode != sz || result.Signals[0].Action != domexec.SignalBuy) {
			t.Fatalf("unexpected buy signal: %+v", result.Signals)
		}
	}

	beforeCorrection := frontier()
	publish(d4, event(sz, "深市更正", d3, nil, d4))
	now := time.Now().Add(time.Minute)
	for _, tc := range []struct {
		id   string
		at   time.Time
		want string
	}{
		{frontier(), d4, "深市恢复"},
		{beforeCorrection, now, "深市恢复"},
		{frontier(), now, "深市更正"},
	} {
		key := domainEval.SecurityNameKey{Code: sz}
		found, err := repo.LoadSecurityNames(domainEval.WithDailySnapshot(ctx, tc.id), tc.at, []domainEval.SecurityNameKey{key})
		if err != nil || found[key] != tc.want {
			t.Fatalf("correction snapshot %s at %s: got %v, want %q (%v)", tc.id, tc.at, found, tc.want, err)
		}
	}
	frontierID, _ := strconv.ParseInt(frontier(), 10, 64)
	days, err := marketingest.Coverage(ctx, db, marketingest.CoverageQuery{
		Source: marketingest.DailySource, Dataset: "namechange", Start: d0, End: d2,
		Snapshot: frontierID, AsOf: now, Limit: 3,
	})
	if err != nil || len(days) != 3 || days[0].State != "gap" || days[1].State != "published" || days[2].State != "gap" {
		t.Fatalf("announcement coverage not reported by calendar date: %+v (%v)", days, err)
	}
	// A previous same-day test run may already have a visible catalogue.
	catalogueCode := fmt.Sprintf("%06d.BJ", 833001+previousRuns)
	var observed time.Time
	if err := store.SaveReferences(ctx, "stock_basic", []map[string]any{
		{"ts_code": catalogueCode, "name": "目录证券", "exchange": "BSE", "list_date": d0.Format(time.DateOnly), "list_status": "L"},
	}); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRowContext(ctx, "SELECT visible_at FROM market_ingest.daily_revision WHERE dataset='stock_basic' ORDER BY id DESC LIMIT 1").Scan(&observed); err != nil {
		t.Fatal(err)
	}
	observed = observed.In(time.FixedZone("Asia/Shanghai", 8*3600))
	req.Formula, req.Universe = fmt.Sprintf("GETNAMEOFCODE(-1,'%s')", catalogueCode), []string{catalogueCode}
	for _, tc := range []struct {
		at      time.Time
		visible bool
	}{{d2, false}, {observed.Add(-time.Microsecond), false}, {observed, true}, {observed.AddDate(0, 0, 1), false}} {
		req.AsOfDate = tc.at
		result, err := svc.Evaluate(ctx, req)
		if err != nil || result == nil || (result.Result.StringValues == nil || len(result.Result.StringValues.Values) != 1) {
			t.Fatalf("catalogue lookup failed: %+v (%v)", result, err)
		}
		got := result.Result.StringValues.Values[0]
		if got.Valid != tc.visible || tc.visible && got.Text != "目录证券" {
			t.Errorf("catalogue at %s: got %+v, expected visible=%t", tc.at, got, tc.visible)
		}
	}
}
