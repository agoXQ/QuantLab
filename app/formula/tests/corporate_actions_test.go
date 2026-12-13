package tests

import (
	"context"
	"database/sql"
	"fmt"
	"math"
	"os"
	"strconv"
	"testing"
	"time"

	domexec "github.com/agoXQ/QuantLab/app/backtest/domain/executor"
	dommarket "github.com/agoXQ/QuantLab/app/backtest/domain/marketdata"
	backteststrategy "github.com/agoXQ/QuantLab/app/backtest/infrastructure/strategy"
	"github.com/agoXQ/QuantLab/app/formula/application/formula"
	domainEval "github.com/agoXQ/QuantLab/app/formula/domain/evaluator"
	"github.com/agoXQ/QuantLab/app/formula/domain/series"
	"github.com/agoXQ/QuantLab/app/formula/infrastructure/dataport"
	"github.com/agoXQ/QuantLab/app/formula/infrastructure/evaluator"
	"github.com/agoXQ/QuantLab/app/formula/infrastructure/indicators"
	vars "github.com/agoXQ/QuantLab/app/formula/infrastructure/variable"
	marketVO "github.com/agoXQ/QuantLab/app/market/domain/valueobject"
	"github.com/agoXQ/QuantLab/app/market/infrastructure/postgres"
	marketingest "github.com/agoXQ/QuantLab/app/market/infrastructure/postgres/market_ingest"
	"github.com/agoXQ/QuantLab/pkg/formulaprofile"
	_ "github.com/lib/pq"
)

func TestTDXCorporateActionsCatalog(t *testing.T) {
	svc := formula.WithDailyFieldsCapabilities(newService())
	ctx, _ := formulaprofile.With(context.Background(), "tdx_daily_v1")
	for _, expr := range []string{"MAINBUSINESS", "MAINBUSINESS()", "SPLIT(0,0)", "SPLIT(1,1)", "SPLITBARS(0,2)", "DIVFACTOR(0)", "DIVFACTOR(1)", "DIVFACTOR(2)"} {
		got, err := svc.Compile(ctx, expr)
		if err != nil || !got.Valid {
			t.Errorf("%s should compile: %+v (%v)", expr, got, err)
		}
		got, err = svc.Compile(context.Background(), expr)
		if err != nil || got.Valid {
			t.Errorf("%s must stay outside legacy: %+v (%v)", expr, got, err)
		}
	}
	for _, expr := range []string{"MAINBUSINESS(1)", "SPLIT(0,2)", "SPLITBARS(-1,0)", "DIVFACTOR(3)", "DIVFACTOR(C)"} {
		got, err := svc.Compile(ctx, expr)
		if err != nil || got.Valid {
			t.Errorf("%s should reject unsupported parameters: %+v (%v)", expr, got, err)
		}
	}
}

func TestPostgres_TDXCorporateActionsVisibilityAndAnchors(t *testing.T) {
	dsn := os.Getenv("COMPANY_HISTORY_TEST_DSN")
	if dsn == "" {
		t.Skip("set COMPANY_HISTORY_TEST_DSN to a disposable PostgreSQL database")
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
	var base time.Time
	var revisionCount int
	if err := db.QueryRowContext(ctx, `SELECT COALESCE(min(trade_date),DATE '2025-05-19')-16,count(*) FROM market_ingest.daily_revision WHERE dataset='dividend'`).Scan(&base, &revisionCount); err != nil {
		t.Fatal(err)
	}
	stock := fmt.Sprintf("%06d.SZ", revisionCount+1)
	business := "fina_mainbz/" + stock
	days := make([]time.Time, 8)
	for i := range days {
		days[i] = base.AddDate(0, 0, i)
	}
	if err := store.SaveCalendar(ctx, days[0], days[7], days); err != nil {
		t.Fatal(err)
	}
	// Represent a calendar with trustworthy publication evidence before the tested sessions.
	if _, err := db.ExecContext(ctx, `UPDATE market_ingest.daily_revision SET visible_at=$1 WHERE dataset='trade_cal' AND trade_date BETWEEN $2 AND $3`,
		days[0].Add(-24*time.Hour), days[0], days[7]); err != nil {
		t.Fatal(err)
	}
	save := func(dataset string, date, at time.Time, values ...map[string]any) {
		t.Helper()
		if err := store.SaveWithVisibility(ctx, dataset, date, at, values); err != nil {
			t.Fatalf("%s on %s: %v", dataset, date, err)
		}
	}
	report := func(actual time.Time, names ...string) map[string]any {
		rows := make([]map[string]any, 0, len(names)+1)
		rows = append(rows, map[string]any{"segment_type": "P", "bz_item": "产品分项"})
		for _, name := range names {
			rows = append(rows, map[string]any{"segment_type": "I", "bz_item": name})
		}
		return map[string]any{"ts_code": stock, "actual_date": actual.Format(time.DateOnly), "segments": rows}
	}
	firstMonthOfQuarter := time.Month((int(base.Month())-1)/3*3 + 1)
	quarterStart := time.Date(base.Year(), firstMonthOfQuarter, 1, 0, 0, 0, 0, time.UTC)
	newReport := quarterStart.AddDate(0, 0, -1)
	oldReport := quarterStart.AddDate(0, -3, -1)
	save(business, oldReport, days[0].Add(9*time.Hour), report(days[0], "旧主营"))
	save(business, newReport, days[1].Add(9*time.Hour), report(days[4], "新主营甲", "新主营乙"))
	evt := func(stockPerShare, cash float64) map[string]any {
		return map[string]any{"ts_code": stock, "stock_per_share": stockPerShare, "cash_per_share": cash}
	}
	for _, i := range []int{0, 1, 3, 5} {
		save("dividend", days[i], days[i].Add(8*time.Hour))
	}
	save("dividend", days[2], days[2].Add(8*time.Hour), evt(1, 0.4))
	save("dividend", days[4], days[4].Add(8*time.Hour), evt(0, 1.2))
	// The published future-effective event must be invisible at the last queried bar.
	save("dividend", days[7], days[5].Add(9*time.Hour), evt(0, 100))
	for i, factor := range []float64{1, 1, 2, 2, 2.5, 2.5, 0, 4} {
		if factor > 0 {
			save("adj_factor", days[i], days[i].Add(8*time.Hour), map[string]any{"ts_code": stock, "adj_factor": factor})
		}
	}
	id, err := marketingest.LatestSnapshot(ctx, db, marketingest.DailySource)
	if err != nil {
		t.Fatal(err)
	}
	pinned := strconv.FormatInt(id, 10)
	save("dividend", days[4], days[5].Add(9*time.Hour), evt(0, 1.8))
	save("adj_factor", days[4], days[5].Add(9*time.Hour), map[string]any{"ts_code": stock, "adj_factor": 10})

	prices := dataport.NewInMemory()
	allBars := mkBars(base, []float64{10, 10, 11, 12, 12, 13, 13, 14})
	var traded []series.Bar
	for i, bar := range allBars {
		if i != 2 {
			traded = append(traded, bar)
		}
	}
	prices.SetBars(stock, traded)
	dataPort := func(mode marketVO.Adjustment) securityTestPort {
		t.Helper()
		repo, err := dataport.NewRepository(dataport.RepositoryConfig{
			DailyFieldsDB: db, Adjustment: mode, Bars: postgres.NewMarketBarRepository(db), Factors: postgres.NewFactorRepository(db)})
		if err != nil {
			t.Fatal(err)
		}
		return securityTestPort{RepositoryDataPort: repo, prices: prices}
	}
	port := dataPort(marketVO.AdjustmentNone)
	engine := formula.WithDailyFieldsCapabilities(newService())
	svc := formula.NewEvaluatorService(engine, evaluator.New(indicators.NewLibrary(), vars.NewRegistry()))
	req := formula.EvaluateRequest{FormulaProfile: "tdx_daily_v1", Universe: []string{stock}, AsOfDate: days[5], DataPort: port, LookbackBars: 12}
	lookup := func(in formula.EvaluateRequest, expression string) *domainEval.Result {
		t.Helper()
		in.Formula = expression
		r, err := svc.Evaluate(ctx, in)
		if err != nil || r == nil || r.DailySnapshotID == "" {
			t.Fatalf("%s returned %+v (%v)", expression, r, err)
		}
		return r.Result
	}
	number := func(in formula.EvaluateRequest, expr string, want float64) {
		t.Helper()
		out := lookup(in, expr)
		if out.Values == nil || len(out.Values.Values) != 1 {
			t.Fatalf("%s has no values: %+v", expr, out)
		}
		n := out.Values.Values[0]
		if math.IsNaN(n) != math.IsNaN(want) || math.Abs(n-want) > 1e-9 {
			t.Errorf("%s at %s snapshot %q = %g, want %g", expr, in.AsOfDate, in.DailySnapshotID, n, want)
		}
	}
	for _, tc := range []struct {
		at         time.Time
		expr, want string
	}{
		{days[0], "MAINBUSINESS", "旧主营"}, {days[3], "MAINBUSINESS", "旧主营"},
		{days[4].Add(5 * time.Hour), "MAINBUSINESS", "旧主营"},
		{days[4], "MAINBUSINESS", "新主营乙、新主营甲"},
		{days[4], "REF(MAINBUSINESS,1)", "旧主营"},
	} {
		rr := req
		rr.AsOfDate = tc.at
		v := lookup(rr, tc.expr).StringValues
		if v == nil || len(v.Values) != 1 || !v.Values[0].Valid || v.Values[0].Text != tc.want {
			t.Errorf("%s at %s = %+v, want %s", tc.expr, tc.at, v, tc.want)
		}
	}
	for _, tc := range []struct {
		expr string
		want float64
	}{
		{"SPLIT(0,0)", 0.5}, {"SPLIT(0,1)", 1.8}, {"SPLIT(1,1)", 0.4},
		{"SPLITBARS(0,0)", 2}, {"SPLITBARS(0,1)", 1}, {"SPLITBARS(0,2)", 1}, {"SPLITBARS(1,2)", 2},
		{"REF(SPLITBARS(0,0),2)", 0}, {"SPLITBARS(2,2)", math.NaN()},
		{"REF(DIVFACTOR(1),2)", 2 / 2.5}, {"REF(DIVFACTOR(2),1)", 2.5}, {"DIVFACTOR(1)", 1},
	} {
		number(req, tc.expr, tc.want)
	}
	old := req
	old.DailySnapshotID = pinned
	number(old, "SPLIT(0,1)", 1.2)
	previous := req
	previous.AsOfDate = days[4]
	number(previous, "SPLIT(0,1)", 1.2)
	short := req
	short.LookbackBars = 1
	number(short, "SPLIT(0,0)", 0.5)
	number(short, "SPLITBARS(0,0)", math.NaN())
	missing := req
	missing.AsOfDate = days[6]
	number(missing, "SPLIT(0,1)", math.NaN())
	number(missing, "REF(DIVFACTOR(1),1)", math.NaN())
	req.RuntimeCache = make(map[string]any)
	for _, tc := range []struct {
		mode marketVO.Adjustment
		want float64
	}{
		{marketVO.AdjustmentNone, 1}, {marketVO.AdjustmentPre, 2 / 2.5}, {marketVO.AdjustmentPost, 2},
	} {
		rr := req
		rr.DataPort = dataPort(tc.mode)
		number(rr, "REF(DIVFACTOR(0),2)", tc.want)
	}

	exec := backteststrategy.NewFormulaExecutor(svc, dataPort(marketVO.AdjustmentPre))
	replayBars := make([]dommarket.Bar, len(traded))
	for i, bar := range traded {
		replayBars[i] = dommarket.Bar{TradeDate: bar.Timestamp, Close: bar.Close}
	}
	for _, tc := range []struct {
		snapshot string
		count    int
	}{{pinned, 0}, {"", 1}} {
		snapshot := tc.snapshot
		if snapshot == "" {
			current, err := marketingest.LatestSnapshot(ctx, db, marketingest.DailySource)
			if err != nil {
				t.Fatal(err)
			}
			snapshot = strconv.FormatInt(current, 10)
		}
		out, err := exec.Execute(ctx, domexec.Request{Formula: "SPLIT(0,1)>1.5 AND REF(DIVFACTOR(0),2)<1",
			FormulaProfile: "tdx_daily_v1", DailySnapshotID: snapshot, Universe: []string{stock}, AsOfDate: days[5],
			LookbackBars: 12, Bars: map[string][]dommarket.Bar{stock: replayBars}})
		if err != nil || out == nil || len(out.Signals) != tc.count {
			t.Fatalf("replay snapshot %q: %+v (%v)", snapshot, out, err)
		}
	}
	if err := store.Save(ctx, business, newReport, []map[string]any{report(days[4], "采集时才可见的修订")}); err != nil {
		t.Fatal(err)
	}
	newest, err := marketingest.LatestSnapshot(ctx, db, marketingest.DailySource)
	if err != nil {
		t.Fatal(err)
	}
	oldPoint, currentPoint := domainEval.CompanyPoint{Code: stock, Day: days[5]}, domainEval.CompanyPoint{Code: stock}
	now := time.Now().Add(time.Minute)
	read, err := port.LoadCompanyData(domainEval.WithDailySnapshot(ctx, strconv.FormatInt(newest, 10)), now,
		domainEval.CompanyQuery{Points: []domainEval.CompanyPoint{oldPoint, currentPoint}, Reports: true})
	if err != nil || read.Reports[oldPoint] != "新主营乙、新主营甲" || read.Reports[currentPoint] != "采集时才可见的修订" {
		t.Fatalf("an observed correction must not alter a historical point: %+v (%v)", read, err)
	}
	coverage, err := marketingest.Coverage(ctx, db, marketingest.CoverageQuery{Source: marketingest.DailySource, Dataset: business,
		Start: oldReport, End: newReport.AddDate(0, 3, 1), AsOf: now, Snapshot: newest, Limit: 4})
	if err != nil || len(coverage) != 3 || coverage[0].State != "published" || coverage[1].State != "published" || coverage[2].State != "gap" {
		t.Fatalf("report coverage must be quarterly: %+v (%v)", coverage, err)
	}

}
