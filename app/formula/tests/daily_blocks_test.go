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
	formula "github.com/agoXQ/QuantLab/app/formula/application/formula"
	domainEval "github.com/agoXQ/QuantLab/app/formula/domain/evaluator"
	"github.com/agoXQ/QuantLab/app/formula/infrastructure/dataport"
	"github.com/agoXQ/QuantLab/app/formula/infrastructure/evaluator"
	"github.com/agoXQ/QuantLab/app/formula/infrastructure/indicators"
	vars "github.com/agoXQ/QuantLab/app/formula/infrastructure/variable"
	"github.com/agoXQ/QuantLab/app/market/infrastructure/postgres"
	marketingest "github.com/agoXQ/QuantLab/app/market/infrastructure/postgres/market_ingest"
	"github.com/agoXQ/QuantLab/pkg/formulaprofile"
	_ "github.com/lib/pq"
)

func TestTDXDailyBlockCatalog(t *testing.T) {
	engine := formula.WithDailyFieldsCapabilities(newService())
	ctx, _ := formulaprofile.With(context.Background(), "tdx_daily_v1")
	for _, expr := range []string{
		"HYBLOCK", "DYBLOCK", "MOREHYBLOCK", "LEVEL1HYBLOCK", "GNBLOCK", "FGBLOCK", "ZSBLOCK",
		"GNBLOCKNUM", "FGBLOCKNUM", "ZSBLOCKNUM", "HYZSCODE", "GNBKZSCODE(1)", "FGBKZSCODE(1)",
		"INBLOCK('GN.航运概念')", "BLOCKSETNUM('GN.航运概念')", "ADVANCE", "DECLINE", "HYSYL", "HYSJL", "INDEXA", "INDEXADV",
		"MAINZSHQ(0,0)", "MAINZSHQ(5,4)", "TOTALHQINFO(1)", "TOTALHQINFO(6)",
	} {
		t.Run(expr, func(t *testing.T) {
			got, err := engine.Compile(ctx, expr)
			if err != nil || !got.Valid {
				t.Fatalf("expected compatible formula to compile: %+v (%v)", got, err)
			}
			legacy, err := engine.Compile(context.Background(), expr)
			if err != nil || !legacy.Valid {
				t.Fatalf("expected the default profile to compile the same formula: %+v (%v)", legacy, err)
			}
		})
	}
	for _, expr := range []string{"MAINZSHQ(6,0)", "MAINZSHQ(1,5)", "MAINZSHQ(1,6)", "MAINZSHQ(1,7)", "MAINZSHQ(1,8)", "MAINZSHQ(1,9)", "MAINZSHQ(1,10)", "MAINZSHQ(1,C)", "MAINZSHQ(1,3.5)", "TOTALHQINFO(0)", "TOTALHQINFO(7)", "TOTALHQINFO(1+0)", "GNBKZSCODE(61)", "FGBKZSCODE(0)"} {
		got, err := engine.Compile(ctx, expr)
		if err != nil || got.Valid {
			t.Errorf("expected invalid/out-of-scope arguments for %s: %+v (%v)", expr, got, err)
		}
	}
}

func TestPostgres_TDXBlockHistoryAndMarketNumbers(t *testing.T) {
	dsn := os.Getenv("BLOCK_HISTORY_TEST_DSN")
	if dsn == "" {
		t.Skip("set BLOCK_HISTORY_TEST_DSN to a disposable database")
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
	var prev time.Time
	if err := db.QueryRowContext(ctx, `SELECT COALESCE(min(trade_date),DATE '2025-05-13')-35 FROM market_ingest.daily_revision`).Scan(&prev); err != nil {
		t.Fatal(err)
	}
	now := prev.AddDate(0, 0, 1)
	future := prev.AddDate(0, 0, 2)
	if err := store.SaveCalendar(ctx, prev, future, []time.Time{prev, now, future}); err != nil {
		t.Fatal(err)
	}
	// Fixture evidence puts the published calendar before the test sessions.
	if _, err := db.ExecContext(ctx, `UPDATE market_ingest.daily_revision SET visible_at=$1 WHERE dataset='trade_cal' AND trade_date BETWEEN $2 AND $3`,
		prev.Add(-2*time.Hour), prev, future); err != nil {
		t.Fatal(err)
	}
	// Independent same-day corrections must be chronologically ordered.
	var offset time.Duration
	save := func(dataset string, day time.Time, rows ...map[string]any) {
		offset += time.Microsecond
		t.Helper()
		if err := store.SaveWithVisibility(ctx, dataset, day, day.Add(9*time.Hour+offset), rows); err != nil {
			t.Fatalf("%s %s: %v", dataset, day, err)
		}
	}
	a, b, c, d := "000001.SZ", "600000.SH", "688001.SH", "920001.BJ"
	stock := func(code string, close, pct, amount float64) map[string]any {
		return map[string]any{"ts_code": code, "close": close, "pct_chg": pct, "vol": 100, "amount": amount}
	}
	save("daily", prev, stock(a, 10, 1, 20000), stock(b, 10, 1, 30000), stock(c, 10, 2, 40000), stock(d, 10, -1, 20000))
	nowPrices := []map[string]any{stock(a, 11, 10, 100000), stock(b, 9, -10, 200000), stock(c, 13, 4, 300000),
		stock(d, 12, 0, 400000), stock("900901.SH", 1, 50, 999999)}
	save("daily", now, nowPrices...)
	limit := func(code string, upper, lower float64) map[string]any {
		return map[string]any{"ts_code": code, "up_limit": upper, "down_limit": lower}
	}
	save("stk_limit", now, limit(a, 11, 9), limit(b, 11, 9), limit(c, 20, 1), limit(d, 20, 1))
	board := func(code, name, kind string, count int) map[string]any {
		return map[string]any{"ts_code": code, "name": name, "idx_type": kind, "idx_count": count}
	}
	mem := func(board, stock string) map[string]any {
		return map[string]any{"ts_code": board, "con_code": stock}
	}
	for _, day := range []time.Time{prev, now, future} {
		save("tdx_index", day, board("880101.TDX", "银行", "行业板块", 1),
			board("880102.TDX", "广东", "地区板块", 1),
			board("880103.TDX", "低估值", "风格板块", 1),
			board("880104.TDX", "航运概念", "概念板块", 1),
			board("880105.TDX", "科技概念", "概念板块", 1),
			board("880106.TDX", "完整空板块", "概念板块", 0),
			board("880107.TDX", "缺页板块", "风格板块", 2))
		first := a
		if day.Equal(prev) {
			first = b
		}
		save("tdx_member", day, mem("880101.TDX", a), mem("880102.TDX", a),
			mem("880103.TDX", a), mem("880104.TDX", first), mem("880105.TDX", a),
			mem("880107.TDX", b))
	}
	save("tdx_daily", prev, map[string]any{"ts_code": "880101.TDX", "close": 10, "up_num": 0, "down_num": 1})
	save("tdx_daily", now, map[string]any{"ts_code": "880101.TDX", "close": 11, "pe": "12.25", "pb": "0.75", "up_num": 1, "down_num": 0})
	save("sw_daily", now, map[string]any{"ts_code": "801780.SI", "pe": 10.4, "pb": 0.95})
	industry := func(l1, n1, l3, n3 string, in, out any) map[string]any {
		return map[string]any{"ts_code": a, "l1_code": l1, "l1_name": n1, "l2_code": "801781.SI", "l2_name": "行业二级",
			"l3_code": l3, "l3_name": n3, "in_date": in, "out_date": out}
	}
	save("index_member_all", prev,
		industry("801780.SI", "原一级", "851001.SI", "原三级", prev.Format(time.DateOnly), now.Format(time.DateOnly)),
		industry("801790.SI", "新一级", "851002.SI", "新三级", now.Format(time.DateOnly), nil))
	save("index_weight", now, mem("000688.SH", c)) // deliberately partial 1 of 50.
	quotes := func(code string, base float64) map[string]any {
		return map[string]any{"ts_code": code, "close": base, "pre_close": base - 1, "open": base + 2, "high": base + 5,
			"low": base - 4, "amount": base * 10, "vol": 50}
	}
	save("index_daily", now, quotes("000001.SH", 100), quotes("399001.SZ", 200), quotes("399006.SZ", 300))
	save("index_daily_major", now, quotes("000688.SH", 400), quotes("899050.BJ", 500),
		quotes("399107.SZ", 600), quotes("399102.SZ", 700))
	frontier, err := marketingest.LatestSnapshot(ctx, db, marketingest.DailySource)
	if err != nil {
		t.Fatal(err)
	}
	snapshot := strconv.FormatInt(frontier, 10)

	prices := dataport.NewInMemory()
	for _, stock := range []string{a, b, c, d, "000688.SH", "801780.SI"} {
		prices.SetBars(stock, mkBars(prev, []float64{10, 11, 12}))
	}
	repo, err := dataport.NewRepository(dataport.RepositoryConfig{DailyFieldsDB: db,
		Bars: postgres.NewMarketBarRepository(db), Factors: postgres.NewFactorRepository(db)})
	if err != nil {
		t.Fatal(err)
	}
	port := securityTestPort{RepositoryDataPort: repo, prices: prices}
	engine := formula.WithDailyFieldsCapabilities(newService())
	svc := formula.NewEvaluatorService(engine, evaluator.New(indicators.NewLibrary(), vars.NewRegistry()))
	run := func(expression, code string, day time.Time, fixed string) *domainEval.Result {
		t.Helper()
		res, err := svc.Evaluate(ctx, formula.EvaluateRequest{Formula: expression, FormulaProfile: "tdx_daily_v1", DataPort: port, Universe: []string{code},
			AsOfDate: day, LookbackBars: 4, DailySnapshotID: fixed})
		if err != nil || res == nil {
			t.Fatalf("%s %s: %v", expression, code, err)
		}
		if res.DailySnapshotID == "" {
			t.Fatal("supplementary snapshot must be returned")
		}
		return res.Result
	}
	number := func(expr, code string, want float64) {
		t.Helper()
		v := run(expr, code, now, "").Values
		if v == nil || len(v.Values) != 1 {
			t.Fatalf("%s returned no numeric values", expr)
		}
		got := v.Values[0]
		if got != want && !(math.IsNaN(got) && math.IsNaN(want)) {
			t.Errorf("%s for %s = %v, want %v", expr, code, got, want)
		}
	}
	text := func(expr, code string, day time.Time, want string) {
		t.Helper()
		v := run(expr, code, day, "").StringValues
		if v == nil || len(v.Values) != 1 || !v.Values[0].Valid || v.Values[0].Text != want {
			t.Errorf("%s for %s = %+v, want %s", expr, code, v, want)
		}
	}
	for _, tc := range []struct{ expr, want string }{
		{"HYBLOCK", "银行"}, {"DYBLOCK", "广东"}, {"GNBLOCK", "航运概念,科技概念"},
		{"GNBKZSCODE(1)", "880104"}, {"GNBKZSCODE(2)", "880105"}, {"HYZSCODE", "880101"},
		{"MOREHYBLOCK", "新三级"}, {"LEVEL1HYBLOCK", "新一级"}, {"REF(LEVEL1HYBLOCK,1)", "原一级"},
	} {
		text(tc.expr, a, now, tc.want)
	}
	text("GNBLOCK", a, prev, "科技概念")
	text("GNBLOCK", b, prev, "航运概念")
	for _, tc := range []struct {
		expr, code string
		want       float64
	}{
		{"GNBLOCKNUM", a, 2}, {"FGBLOCKNUM", a, math.NaN()}, {"ZSBLOCKNUM", c, math.NaN()},
		{"BLOCKSETNUM('GN.航运概念')", a, 1}, {"BLOCKSETNUM('GN.完整空板块')", a, 0},
		{"BLOCKSETNUM('缺页板块')", a, math.NaN()}, {"BLOCKSETNUM('新一级')", a, 1},
		{"HYSYL", a, 12.25}, {"HYSJL", a, 0.75}, {"HYSYL", "801780.SI", 10.4}, {"HYSJL", "801780.SI", 0.95},
		{"ADVANCE", "880101.TDX", 1}, {"DECLINE", "880101.TDX", 0}, {"REF(DECLINE,1)", "880101.TDX", 1}, {"ADVANCE", "000688.SH", math.NaN()},
		{"INDEXA", a, 6000000}, {"INDEXADV", c, math.NaN()},
	} {
		number(tc.expr, tc.code, tc.want)
	}
	for m := 0; m <= 5; m++ {
		base := float64(m * 100)
		if m == 0 {
			base = 200 // Shenzhen stock derives Shenzhen Component.
		}
		for n, want := range []float64{base, base - 1, base + 2, base + 5, base - 4} {
			number(fmt.Sprintf("MAINZSHQ(%d,%d)", m, n), a, want)
		}
	}
	for i, want := range []float64{2, 1, 1, 1, 3, 10} {
		number(fmt.Sprintf("TOTALHQINFO(%d)", i+1), a, want)
	}
	for _, tc := range []struct {
		code string
		want int
	}{{a, 1}, {b, 0}} {
		s := run("INBLOCK('GN.航运概念')", tc.code, now, "").Selection
		if s == nil || len(s.StockCodes) != tc.want {
			t.Errorf("board membership for %s = %+v", tc.code, s)
		}
	}
	weights := []map[string]any{mem("000688.SH", c)}
	for i := 1; i < 50; i++ {
		code := fmt.Sprintf("688%03d.SH", i+1)
		weights = append(weights, mem("000688.SH", code))
		pct := 1.0
		if i > 30 {
			pct = -1
		}
		nowPrices = append(nowPrices, stock(code, 10, pct, 10000))
	}
	for _, idx := range []struct {
		code  string
		count int
	}{
		{"000300.SH", 300}, {"399001.SZ", 500}, {"399006.SZ", 100}, {"899050.BJ", 50},
	} {
		for i := 0; i < idx.count; i++ {
			weights = append(weights, mem(idx.code, fmt.Sprintf("001%03d.SZ", i)))
		}
	}
	save("index_weight", now, weights...)
	save("daily", now, nowPrices...)
	number("ADVANCE", "000688.SH", 31)
	number("DECLINE", "000688.SH", 19)
	number("INDEXADV", c, 31)
	number("ZSBLOCKNUM", c, 1)
	text("ZSBLOCK", c, now, "科创50")
	number("TOTALHQINFO(3)", c, math.NaN())
	number("TOTALHQINFO(4)", c, math.NaN())
	save("tdx_member", now, mem("880101.TDX", a), mem("880102.TDX", a), mem("880103.TDX", a),
		mem("880104.TDX", b), mem("880105.TDX", a), mem("880107.TDX", b), mem("880107.TDX", d))
	number("FGBLOCKNUM", a, 1)
	text("FGBLOCK", a, now, "低估值")
	text("FGBKZSCODE(1)", a, now, "880103")
	// An explicitly timed fixture revision models a same-day correction.
	latest, err := marketingest.LatestSnapshot(ctx, db, marketingest.DailySource)
	if err != nil {
		t.Fatal(err)
	}
	replay := backteststrategy.NewFormulaExecutor(svc, port)
	cache := make(map[string]any)
	for _, fixed := range []string{snapshot, strconv.FormatInt(latest, 10)} {
		want := 0
		if fixed == snapshot {
			want = 1
		}
		s := run("INBLOCK('GN.航运概念')", a, now, fixed).Selection
		if s == nil || len(s.StockCodes) != want {
			t.Errorf("membership for snapshot %q = %+v, want %d", fixed, s, want)
		}
		produced, err := replay.Execute(ctx, domexec.Request{Formula: "INBLOCK('GN.航运概念')", FormulaProfile: "tdx_daily_v1",
			DailySnapshotID: fixed, Universe: []string{a}, AsOfDate: now, LookbackBars: 4,
			Bars: map[string][]dommarket.Bar{a: {{TradeDate: prev}, {TradeDate: now}}}, RuntimeCache: cache})
		if err != nil || produced == nil || len(produced.Signals) != want {
			t.Fatalf("membership replay for snapshot %q = %+v, want %d: %v", fixed, produced, want, err)
		}
	}
	first := time.Date(prev.Year(), prev.Month(), 1, 0, 0, 0, 0, time.UTC).AddDate(0, -1, 0)
	reportDay := first.AddDate(0, 0, 15)
	end := first.AddDate(0, 1, -1)
	if err := store.SaveIndexWeightMonth(ctx, first, end, map[string][]map[string]any{
		reportDay.Format(time.DateOnly): {mem("000688.SH", c)},
	}); err != nil {
		t.Fatal(err)
	}
	completed, err := store.CompleteDates(ctx, "index_weight_month", first, end)
	if err != nil || !completed[end.Format(time.DateOnly)] {
		t.Fatalf("weight month checkpoint missing: %+v (%v)", completed, err)
	}
	weightDates, err := store.CompleteDates(ctx, "index_weight", first, end)
	if err != nil || len(weightDates) != 1 || !weightDates[reportDay.Format(time.DateOnly)] {
		t.Fatalf("expected only the provider's observed day in the monthly range, got %+v (%v)", weightDates, err)
	}
}
