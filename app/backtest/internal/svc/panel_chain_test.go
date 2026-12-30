package svc

import (
	"context"
	"database/sql"
	"encoding/json"
	"math"
	"math/big"
	"os"
	"sort"
	"strconv"
	"testing"
	"time"

	app "github.com/agoXQ/QuantLab/app/backtest/application/backtest"
	job "github.com/agoXQ/QuantLab/app/backtest/domain/backtestjob"
	"github.com/agoXQ/QuantLab/app/backtest/domain/executor"
	"github.com/agoXQ/QuantLab/app/backtest/domain/marketdata"
	vo "github.com/agoXQ/QuantLab/app/backtest/domain/valueobject"
	events "github.com/agoXQ/QuantLab/app/backtest/infrastructure/event"
	provider "github.com/agoXQ/QuantLab/app/backtest/infrastructure/marketdata"
	"github.com/agoXQ/QuantLab/app/backtest/infrastructure/matching"
	mem "github.com/agoXQ/QuantLab/app/backtest/infrastructure/repository/memory"
	pg "github.com/agoXQ/QuantLab/app/backtest/infrastructure/repository/postgres"
	"github.com/agoXQ/QuantLab/app/backtest/infrastructure/strategy"
	"github.com/agoXQ/QuantLab/app/backtest/migrations"
	"github.com/agoXQ/QuantLab/app/formula/infrastructure/dataport"
	"github.com/agoXQ/QuantLab/pkg/replaydata"
	"github.com/google/uuid"
)

func TestPanelRejectedOnce(t *testing.T) {
	t.Setenv("QL_CASH_PANEL", "")
	d := time.Date(2024, 1, 3, 0, 0, 0, 0, time.UTC)
	days := []time.Time{d, d.AddDate(0, 0, 1)}
	p := provider.NewInMemory()
	p.SetBars("300750", []marketdata.Bar{{TradeDate: d, Open: 10, High: 11, Low: 9, Close: 10, Volume: 10000}})
	r := runPanelChain(t, p, []string{"300750"}, days, "ABS(C)")
	if len(r.Orders) != 1 || r.Orders[0].Status != vo.OrderStatusRejected || len(r.Trades) != 0 {
		t.Fatalf("one unfilled instruction expected, orders=%d trades=%d", len(r.Orders), len(r.Trades))
	}
}

func runPanelChain(t *testing.T, p *provider.InMemory, codes []string, days []time.Time, expr string) *app.RunResult {
	return runChainSnapshot(t, p, codes, days, expr, &replaydata.Snapshot{Version: "2026.06.18.135738"}, vo.RebalanceDaily)
}
func runChainSnapshot(t *testing.T, p *provider.InMemory, codes []string, days []time.Time, expr string, data *replaydata.Snapshot, frequency vo.RebalanceFrequency) *app.RunResult {
	t.Helper()
	_, ev := buildFormulaStackWithDailyFields(true)
	return runPanelExecutor(t, p, codes, days, expr, data, frequency, strategy.NewFormulaExecutor(ev, dataport.NewInMemory()))
}
func runPanelExecutor(t *testing.T, p *provider.InMemory, codes []string, days []time.Time, expr string, data *replaydata.Snapshot, frequency vo.RebalanceFrequency, adapter executor.StrategyExecutor, configure ...func(*job.BacktestJob)) *app.RunResult {
	t.Helper()
	version := panelVersion()
	p.SetCalendar(days)
	j := phaseJob(expr, version, "", days[len(days)-1].Format(time.DateOnly))
	j.Universe = codes
	j.Range.Start = days[0]
	j.UserID = 1
	if x := data.Extended; x != nil && x.AccountMode == replaydata.FixedAccountMode {
		j.UserID = x.Owner
		j.AccountSnapshotID = strconv.FormatInt(x.Grant, 10)
	}
	if os.Getenv("QL_CASH_PANEL") == "1" {
		if err := json.Unmarshal([]byte(`{"settlement_version":"cash_v1"}`), &j.Config); err != nil {
			t.Fatal(err)
		}
	}
	j.Config.ExecutionMode = vo.ExecutionModeRebalance
	j.Config.CommissionRate = .0003
	j.Config.MinCommission = 5
	j.Config.SlippageRate = .001
	j.Config.StampDutyMode = "historical"
	j.Config.StampDutyVersion = job.HistoricalStampDutyVersion

	j.Status = vo.JobStatusCreated
	j.InitialCapital = 1000000
	j.Config.RebalanceFrequency = frequency
	j.Config.MaxPositionCount = 1
	j.Config.SnapshotID = "isolated-daily-audit"
	j.Config.ReplayData = data
	j.Config.WarmupStart = days[0].Format(time.DateOnly)
	j.Config.LookbackBars = 1
	for _, tc := range chainCases {
		if expr == tc.expr {
			j.Config.LookbackBars = tc.width
		}
	}
	switch expr {
	case "DYNAINFO(93)", "DYNAINFO(94)":
		j.Config.LookbackBars = 3
		j.Config.RequiresAmount = true
	case "CALCSTOCKINDEX('300750.SZ','BOLL',1)":
		j.Config.LookbackBars = 20
	case "STD(C,3)", "BOLL_UP(C,3,2)", "BOLL_DOWN(C,3,2)":
		j.Config.LookbackBars = 3
	}
	for _, f := range configure {
		f(j)
	}
	jobs := mem.NewJobRepository()
	deps := app.Dependencies{Jobs: jobs, Orders: mem.NewOrderRepository(), Trades: mem.NewTradeRepository(), Portfolios: mem.NewPortfolioRepository(), Reports: mem.NewReportRepository(), Executor: adapter, Matching: matching.NewNextOpenEngine(matching.EngineConfig{Now: time.Now}), MarketData: p, OpenFrozen: func(context.Context, *job.BacktestJob) (marketdata.Provider, error) { return p, nil }, Publisher: events.Noop{}, Clock: time.Now}
	persist := os.Getenv("QL_PERSIST_PANEL") == "1"
	if persist {
		db, e := sql.Open("postgres", os.Getenv("QL38_PANEL"))
		if e != nil {
			t.Fatal(e)
		}
		defer db.Close()
		db.SetMaxOpenConns(1)
		name := "panel_" + uuid.New().String()[:8]
		if _, e = db.Exec("create schema " + name); e != nil {
			t.Fatal(e)
		}
		defer db.Exec("drop schema " + name + " cascade")
		if _, e = db.Exec("set search_path to " + name); e != nil {
			t.Fatal(e)
		}
		if _, e = db.Exec(migrations.Schema()); e != nil {
			t.Fatal(e)
		}
		deps.Jobs = pg.NewJobRepository(db)
		deps.Orders = pg.NewOrderRepository(db)
		deps.Trades = pg.NewTradeRepository(db)
		deps.Portfolios = pg.NewPortfolioRepository(db)
		deps.Reports = pg.NewReportRepository(db)
	}
	svc := app.NewService(deps)
	if err := deps.Jobs.Create(t.Context(), j); err != nil {
		t.Fatal(err)
	}
	result, err := svc.Run(t.Context(), j.ID)
	if err != nil {
		t.Fatal(err)
	}
	if persist {
		ctx := t.Context()
		orders, e := svc.GetOrders(ctx, j.ID)
		if e != nil || len(orders) != len(result.Orders) {
			t.Fatal("orders", e)
		}
		for i, o := range orders {
			v := result.Orders[i]
			if v.ID != o.ID || v.Status != o.Status || v.FilledQty != o.FilledQty || v.Quantity != o.Quantity || (v.Settlement == nil) != (o.Settlement == nil) || v.Settlement != nil && *v.Settlement != *o.Settlement {
				t.Fatal("persisted order", i)
			}
		}
		trades, e := svc.GetTrades(ctx, j.ID)
		if e != nil || len(trades) != len(result.Trades) {
			t.Fatal("fills", e)
		}
		// Compare persisted projections at their declared NUMERIC scale.
		// Never use rounded snapshots to fund a subsequent order.
		projected := func(v float64, scale int) float64 {
			rat, ok := new(big.Rat).SetString(strconv.FormatFloat(v, 'f', -1, 64))
			if !ok {
				t.Fatal("nonfinite money")
			}
			x, err := strconv.ParseFloat(rat.FloatString(scale), 64)
			if err != nil {
				t.Fatal(err)
			}
			return x
		}
		for i, tr := range trades {
			v := result.Trades[i]
			if tr.OrderID != v.OrderID || tr.Quantity != v.Quantity || tr.StockCode != v.StockCode || tr.Side != v.Side || tr.Price != projected(v.Price, 4) || tr.Commission != projected(v.Commission, 4) || tr.StampDuty != projected(v.StampDuty, 4) || tr.Slippage != projected(v.Slippage, 4) {
				t.Fatal("persisted fill", i, tr, v)
			}
		}
		snaps, e := svc.GetSnapshots(ctx, j.ID)
		if e != nil || len(snaps) != len(days) {
			t.Fatal("snapshots", e)
		}
		for i, s := range snaps {
			if s.TotalAsset != projected(result.Snapshots[i].TotalAsset, 2) || s.Cash != projected(result.Snapshots[i].Cash, 2) || s.TradeDate.Format(time.DateOnly) != days[i].Format(time.DateOnly) {
				t.Fatal("snapshot", i)
			}
		}
		report, e := svc.GetReport(ctx, j.ID)
		if e != nil || report == nil || report.TotalReturn != projected(result.Report.TotalReturn, 6) || report.AnnualReturn != projected(result.Report.AnnualReturn, 6) {
			t.Fatal("report", e)
		}
	}
	return result
}

func TestPanelParity(t *testing.T) {
	if os.Getenv("QL_PERSIST_PANEL") != "1" {
		t.Skip("dedicated disposable postgres required")
	}
	db, p, codes, days, leaders := chainInputs(t)
	for _, expr := range []string{"AMO()", "RANK(C)"} {
		for _, mode := range []string{"legacy", "cash_v1"} {
			t.Run(expr+"/"+mode, func(t *testing.T) {
				t.Setenv("QL_CASH_PANEL", map[string]string{"legacy": "", "cash_v1": "1"}[mode])
				r := runPanelChain(t, p, codes, days, expr)
				verifyLedger(t, db, r, days)
				if mode == "cash_v1" {
					verifyPlans(t, r, leaders[expr])
					// Truncate before the last year. No end-of-range fill may change earlier assets.
					prefix := days[:len(days)-243]
					short := runPanelChain(t, p, codes, prefix, expr)
					verifyLedger(t, db, short, prefix)
					for i, s := range short.Snapshots {
						if s.TotalAsset != r.Snapshots[i].TotalAsset || s.Cash != r.Snapshots[i].Cash {
							t.Fatal("prefix drift", i)
						}
					}
				}
				t.Log("orders", len(r.Orders), "trades", len(r.Trades))
			})
		}
	}
}

func TestMarketChain(t *testing.T) {
	db, p, codes, days, leaders := chainInputs(t)
	for _, expr := range []string{"AMO()", "MAX(C,O)", "MIN(C,O)", "ABS(-C)", "FRACPART(C)", "ATAN(C)", "SQRT(C*C)", "POW(C,2)", "LN(C)", "LOG(C)", "FLOOR(C)", "CEILING(C)", "REVERSE(C)", "INTPART(C)", "IFC(C>O,C,O)", "IFN(C>O,O,C)", "ACOS(C/H)", "ASIN(C/H)", "DATE()", "MAX6(C,O,H,L,0,0)", "MIN6(C,O,H,L,H,H)", "SIN(C/H)", "COS(C/H)", "TAN(C/H)", "EXP(C/H)", "ROUND(C)", "ROUND2(C,2)", "STD(C,3)", "BOLL_UP(C,3,2)", "BOLL_DOWN(C,3,2)", "RANK(C)", "PERCENT_RANK(C)", "UNIVERSE_AVG(C)"} {
		t.Run(expr, func(t *testing.T) {
			r := runPanelChain(t, p, codes, days, expr)
			if len(r.Snapshots) != len(days) || r.Report == nil || (len(r.Trades) == 0) != (expr == "REVERSE(C)") {
				t.Fatal("incomplete report")
			}
			if picks := leaders[expr]; picks != nil && os.Getenv("QL_CASH_PANEL") == "1" {
				verifyPlans(t, r, picks)
			}
			verifyLedger(t, db, r, days)
			t.Log("orders", len(r.Orders), "trades", len(r.Trades), "snapshots", len(r.Snapshots))
		})
	}
}

// Derive all target changes from raw leaders and the independently
// reconciled end-of-day holdings, without using the strategy planner.
func verifyPlans(t *testing.T, r *app.RunResult, picks map[time.Time]marketdata.Bar) {
	index := 0
	for _, s := range r.Snapshots {
		p, known := picks[s.TradeDate.UTC()]
		if !known {
			t.Fatal("missing daily leader", s.TradeDate)
		}
		var want int64
		if p.StockCode != "" && !p.Halted {
			want = int64(s.TotalAsset/p.Close/100) * 100
		}
		check := func(code string, delta int64) {
			if delta == 0 {
				return
			}
			side := vo.OrderSideBuy
			if delta < 0 {
				side = vo.OrderSideSell
				delta = -delta
			}
			if index >= len(r.Orders) {
				t.Fatal("missing plan", s.TradeDate)
			}
			o := r.Orders[index]
			index++
			if o.StockCode != code || o.Side != side || o.Quantity != delta || o.SubmittedAt.Format(time.DateOnly) != s.TradeDate.Format(time.DateOnly) {
				t.Fatalf("plan mismatch %v expected %s %v %d got %s %v %d at %v", s.TradeDate, code, side, delta, o.StockCode, o.Side, o.Quantity, o.SubmittedAt)
			}
		}
		for _, pos := range s.Positions {
			if pos.StockCode != p.StockCode {
				check(pos.StockCode, -pos.Quantity)
			} else if want > 0 {
				want -= pos.Quantity
			}
		}
		check(p.StockCode, want)
	}
	if index != len(r.Orders) {
		t.Fatal("trailing plans")
	}
}

func verifyLedger(t *testing.T, db *sql.DB, r *app.RunResult, days []time.Time) {
	t.Helper()
	eq := func(a, b float64) {
		t.Helper()
		if !(math.Abs(a-b) <= 1e-8*max(1, math.Abs(b))) {
			t.Fatalf("ledger got %.10g want %.10g", a, b)
		}
	}
	cash := 1e6
	exact := new(big.Int).Mul(big.NewInt(1e6), big.NewInt(1e13))
	qty := map[string]int64{}
	last := map[string]float64{}
	idx := 0
	dates := map[string]int{}
	for i, d := range days {
		dates[d.Format(time.DateOnly)] = i
	}
	orders := map[int64]int{}
	for i, o := range r.Orders {
		if _, dup := orders[o.ID]; dup || o.Quantity <= 0 || o.Quantity%100 != 0 {
			t.Fatal("duplicate or invalid lot", o.ID)
		}
		orders[o.ID] = i
	}
	prices := map[string]map[string][2]float64{}
	price := func(code string, d time.Time) [2]float64 {
		if prices[code] == nil {
			prices[code] = map[string][2]float64{}
			source := "bars"
			if os.Getenv("QL_EXTRA_DIAGNOSTIC") == "1" {
				source = "diagnostic_bars"
			}
			rows, err := db.Query("select d,o,c from "+source+" where code=$1", code)
			if err != nil {
				t.Fatal(err)
			}
			defer rows.Close()
			for rows.Next() {
				var day time.Time
				var x [2]float64
				if err := rows.Scan(&day, &x[0], &x[1]); err != nil {
					t.Fatal(err)
				}
				prices[code][day.Format(time.DateOnly)] = x
			}
			if err := rows.Err(); err != nil {
				t.Fatal(err)
			}
		}
		return prices[code][d.Format(time.DateOnly)]
	}
	var asset, maxDrift float64
	lastCash := cash
	var negativeDays, overLimit int
	var minCash float64
	for i, s := range r.Snapshots {
		day := days[i]
		key := day.Format(time.DateOnly)
		if s.TradeDate.Format(time.DateOnly) != key {
			t.Fatal("date drift")
		}
		before := cash
		for idx < len(r.Trades) && r.Trades[idx].TradeTime.Format(time.DateOnly) == key {
			tr := r.Trades[idx]
			idx++
			k, ok := orders[tr.OrderID]
			if !ok {
				t.Fatal("unpaired trade")
			}
			delete(orders, tr.OrderID)
			o := r.Orders[k]
			if o.Status != vo.OrderStatusFilled || o.FilledQty != tr.Quantity || o.Quantity < tr.Quantity || o.Side != tr.Side || o.StockCode != tr.StockCode || dates[o.SubmittedAt.Format(time.DateOnly)]+1 != i {
				t.Fatal("order mismatch")
			}
			open := price(tr.StockCode, day)[0]
			if open <= 0 {
				t.Fatal("missing open")
			}
			sign := 1.0
			tax := 0.0
			if tr.Side == vo.OrderSideSell {
				sign = -1
				tax = .001
				if key >= "2023-08-28" {
					tax = .0005
				}
			}
			px := open + sign*open/1000
			gross := px * float64(tr.Quantity)
			fee := max(5, gross*3/10000)
			eq(tr.Price, px)
			eq(o.FilledPrice, px)
			eq(tr.Slippage, open*float64(tr.Quantity)/1000)
			eq(tr.Commission, fee)
			eq(tr.StampDuty, gross*tax)
			// Rebuild the ledger with the configured execution factors. Keep
			// the independent additive-price calculation above as a separate check.
			// Cash debits/credits are posted once per fill, including both fees.
			factor := 1.001
			if sign < 0 {
				factor = .999
			}
			notional := (open * factor) * float64(tr.Quantity)
			charges := max(5, notional*.0003) + notional*tax
			movement := -sign*notional - charges
			eq(movement, -sign*gross-fee-gross*tax)
			if os.Getenv("QL_CASH_PANEL") == "1" {
				if sign == 1 && tr.Quantity < o.Quantity {
					// One extra lot must be unaffordable even after the minimum-fee kink.
					gross := new(big.Int).Mul(big.NewInt(int64(math.Round(open*1e6))*1001), big.NewInt(tr.Quantity+100))
					fee := new(big.Int).Mul(gross, big.NewInt(3))
					if fee.Cmp(big.NewInt(5e13)) < 0 {
						fee.SetInt64(5e13)
					}
					if gross.Mul(gross, big.NewInt(10000)).Add(gross, fee).Cmp(exact) <= 0 {
						t.Fatal("unnecessary reduction", key)
					}
				}
				cash = auditCash(t, exact, open, tr.Quantity, sign == 1, key)
				if o.Settlement == nil || o.Settlement.SlotsAfter > 1 {
					t.Fatal("missing decision or excess position")
				}
				recorded, ok := new(big.Rat).SetString(o.Settlement.CashAfter)
				if !ok || recorded.Cmp(new(big.Rat).SetFrac(exact, big.NewInt(1e13))) != 0 {
					t.Fatal("exact cash mismatch", key)
				}
			} else {
				cash += movement
			}
			qty[tr.StockCode] += int64(sign) * tr.Quantity
			if qty[tr.StockCode] < 0 {
				t.Fatal("negative position")
			}
			if qty[tr.StockCode] == 0 {
				delete(qty, tr.StockCode)
			}
		}
		// Check the day's movement separately from long-horizon rounding
		// drift. Use TD D8's absolute or relative bound for accumulated cash.
		if cash < -1e-6 {
			negativeDays++
			minCash = min(minCash, cash)
		}
		if len(qty) > 1 {
			overLimit++
		}
		eq(s.Cash-lastCash, cash-before)
		lastCash = s.Cash
		maxDrift = max(maxDrift, math.Abs(s.Cash-cash))
		if !(math.Abs(s.Cash-cash) <= 1e-6*max(1, math.Abs(cash))) {
			t.Fatalf("cash error %g on %s", maxDrift, key)
		}
		if len(s.Positions) != len(qty) {
			t.Fatal("holding count")
		}
		var mv float64
		for _, pos := range s.Positions {
			c := pos.StockCode
			if pos.Quantity != qty[c] || qty[c] <= 0 {
				t.Fatal("shares")
			}
			if close := price(c, day)[1]; close > 0 {
				last[c] = close
			}
			val := float64(qty[c]) * last[c]
			eq(pos.MarketValue, val)
			mv += val
		}
		asset = cash + mv
		eq(s.MarketValue, mv)
		eq(s.TotalAsset, asset)
	}
	if idx != len(r.Trades) {
		t.Fatal("trailing trades")
	}
	for _, i := range orders {
		o := r.Orders[i]
		if o.Status != vo.OrderStatusRejected && !(o.Status == vo.OrderStatusCanceled && o.Reason == "end_of_range") && !(o.Status == vo.OrderStatusPending && dates[o.SubmittedAt.Format(time.DateOnly)] == len(days)-1) {
			t.Fatal("unexplained order", o.Status)
		}
	}
	if os.Getenv("QL_CASH_PANEL") == "1" && (negativeDays != 0 || overLimit != 0) {
		t.Errorf("negative=%d excess=%d", negativeDays, overLimit)
	}
	t.Log("max absolute cash error", maxDrift, "end asset", asset, "negative cash days", negativeDays, "minimum cash", minCash, "above target count days", overLimit)
	eq(r.Report.TotalReturn, (asset-1e6)/1e6)
}

func TestCashOpen(t *testing.T) {
	t.Setenv("QL_CASH_PANEL", "1")
	d := time.Date(2024, 1, 3, 0, 0, 0, 0, time.UTC)
	days := []time.Time{d, d.AddDate(0, 0, 1), d.AddDate(0, 0, 2)}
	p := provider.NewInMemory()
	for _, code := range []string{"300750", "000001"} {
		var bars []marketdata.Bar
		for i, day := range days {
			b := marketdata.Bar{TradeDate: day, Open: 10, High: 13, Low: 9, Close: 10, Volume: 10000}
			if code == "300750" {
				if i == 0 {
					b.Close = 11
				}
				if i == 1 {
					b.Open = 12
				}
				if i == 2 {
					b.Halted = true
					b.Volume = 0
				}
			} else if i == 1 {
				b.Close = 12
			}
			bars = append(bars, b)
		}
		p.SetBars(code, bars)
	}
	r := runPanelChain(t, p, []string{"000001", "300750"}, days, "ABS(C)")
	if r.Snapshots[1].Cash < 0 || r.Trades[0].Quantity != 83200 {
		t.Errorf("jump: cash=%g shares=%d", r.Snapshots[1].Cash, r.Trades[0].Quantity)
	}
	if len(r.Snapshots[2].Positions) != 1 || len(r.Trades) != 1 {
		t.Errorf("halted sale freed slot: positions=%d fills=%d", len(r.Snapshots[2].Positions), len(r.Trades))
	}
}

// Independent fixed-point oracle: six decimals of raw price, three
// slippage digits, four fee digits. No production settlement helpers.
func auditCash(t *testing.T, balance *big.Int, open float64, shares int64, buy bool, day string) float64 {
	raw := math.Round(open * 1e6)
	if raw/1e6 != open {
		t.Fatal("unexpected price precision")
	}
	factor := int64(999)
	if buy {
		factor = 1001
	}
	gross := new(big.Int).Mul(big.NewInt(int64(raw)*factor), big.NewInt(shares))
	fee := new(big.Int).Mul(gross, big.NewInt(3))
	if fee.Cmp(big.NewInt(5e13)) < 0 {
		fee.SetInt64(5e13)
	}
	if !buy {
		ppm := int64(10)
		if day >= "2023-08-28" {
			ppm = 5
		}
		fee.Add(fee, new(big.Int).Mul(gross, big.NewInt(ppm)))
	}
	gross.Mul(gross, big.NewInt(10000))
	if buy {
		balance.Sub(balance, gross)
	} else {
		balance.Add(balance, gross)
	}
	balance.Sub(balance, fee)
	if balance.Sign() < 0 {
		t.Fatal("intraday overdraft", day)
	}
	v, _ := new(big.Rat).SetFrac(balance, big.NewInt(1e13)).Float64()
	return v
}

// Each disposable relation represents a separately audited input set.
// Pin cardinalities: selecting a new profile must not weaken an older check.
type rawPanelSpec struct {
	prices, stops       string
	rows, stocks, halts int
}

func rawPanel(t *testing.T) rawPanelSpec {
	t.Helper()
	switch os.Getenv("QL45_LISTED") {
	case "":
		return rawPanelSpec{"raw44.prices", "", 7698397, 5746, 0}
	case "1":
		return rawPanelSpec{"listed45", "stops45", 7664442, 5746, 14006}
	case "2":
		return rawPanelSpec{"bars", "stops48", 7663017, 5745, 17342}
	case "3":
		return rawPanelSpec{"bars", "stops50", 7663017, 5745, 18234}
	case "4":
		return rawPanelSpec{"bars", "stops51", 7663017, 5745, 18375}
	case "5":
		// 000792: suspension through 2021-08-09, verified by CNInfo
		// 1207823843, 1207838318 and 1210709225. Diagnostic only.
		return rawPanelSpec{"bars", "stops52", 7663017, 5745, 18666}
	case "6":
		// Additional suspension of listing (SSE 2021-051), no executable quote.
		return rawPanelSpec{"bars", "stops53", 7663017, 5745, 18781}
	default:
		t.Fatal("unknown listing filter")
		return rawPanelSpec{}
	}
}

func panelVersion() string {
	if os.Getenv("QL45_RAW") == "1" {
		return "tushare-daily-raw-v1"
	}
	return "2026.06.18.135738"
}

func chainInputs(t *testing.T) (*sql.DB, *provider.InMemory, []string, []time.Time, map[string]map[time.Time]marketdata.Bar) {
	dsn := os.Getenv("QL38_PANEL")
	if dsn == "" {
		t.Skip("requires isolated panel")
	}
	db, e := sql.Open("postgres", dsn)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { db.Close() })
	table := "bars"
	expected, universe := 7480818, 5520
	var raw rawPanelSpec
	if os.Getenv("QL45_RAW") == "1" {
		raw = rawPanel(t)
		if os.Getenv("QL_EXTRA_DIAGNOSTIC") == "1" || os.Getenv("QL_BSE_DIAGNOSTIC") == "1" || os.Getenv("QL_ISSUER_DIAGNOSTIC") == "1" || (os.Getenv("QL_HALT_DIAGNOSTIC") == "1") != (raw.halts > 0) {
			t.Fatal("do not mix price or halt panels")
		}
		expected, universe, table = raw.rows, raw.stocks, raw.prices
	} else if os.Getenv("QL45_LISTED") != "" {
		t.Fatal("listing filter requires raw prices")
	}
	if os.Getenv("QL_EXTRA_DIAGNOSTIC") == "1" {
		table = "diagnostic_bars"
		expected += 8
	}
	rows, e := db.Query("select code,d,o,h,l,c,v,a from " + table + " order by code,d")
	if e != nil {
		t.Fatal(e)
	}
	defer rows.Close()
	p := provider.NewInMemory()
	// Retrospective risk diagnostic only. No synthetic price or executable
	// volume. Exclude conflicts and do not publish a historical version.
	halts := map[string][]time.Time{}
	if os.Getenv("QL_HALT_DIAGNOSTIC") == "1" {
		haltQuery := diagnosticHaltQuery()
		if raw.halts > 0 {
			haltQuery = "select code,d from " + raw.stops + " order by code,d"
		}
		h, err := db.Query(haltQuery)
		if err != nil {
			t.Fatal(err)
		}
		for h.Next() {
			var code string
			var day time.Time
			if err = h.Scan(&code, &day); err != nil {
				t.Fatal(err)
			}
			halts[code] = append(halts[code], day.UTC())
		}
		if err = h.Err(); err != nil {
			t.Fatal(err)
		}
		h.Close()
		if raw.halts > 0 {
			count := 0
			for _, dates := range halts {
				count += len(dates)
			}
			if count != raw.halts {
				t.Fatal("incomplete stop evidence", count)
			}
		}
		if os.Getenv("QL_BSE_DIAGNOSTIC") == "1" {
			for _, code := range []string{"920171", "920526"} {
				n := 0
				for _, day := range halts[code] {
					if day.Year() == 2023 && day.Month() == 11 && day.Day() >= 28 {
						n++
					}
				}
				if n != 3 {
					t.Fatal("incomplete halt evidence", code, n)
				}
			}
		}
	}
	var codes []string
	var bs []marketdata.Bar
	calendar := map[time.Time]bool{}
	// Single-position diagnostics. Maximum descending rank means the
	// smallest close. Rows are in code order, so retain the first tie.
	leaders := map[string]map[time.Time]marketdata.Bar{"RANK(C)": {}, "AMO()": {}}
	n := 0
	flush := func() {
		if len(bs) > 0 {
			for _, day := range halts[bs[0].StockCode] {
				bs = append(bs, marketdata.Bar{TradeDate: day, Halted: true, Close: math.NaN(), Open: math.NaN(), High: math.NaN(), Low: math.NaN()})
			}
			p.SetBars(bs[0].StockCode, bs)
			codes = append(codes, bs[0].StockCode)
			bs = bs[:0]
		}
	}
	for rows.Next() {
		var b marketdata.Bar
		if e = rows.Scan(&b.StockCode, &b.TradeDate, &b.Open, &b.High, &b.Low, &b.Close, &b.Volume, &b.Amount); e != nil {
			t.Fatal(e)
		}
		if len(bs) > 0 && bs[0].StockCode != b.StockCode {
			flush()
		}
		b.Halted = b.Volume <= 0
		b.TradeDate = b.TradeDate.UTC()
		if !b.Halted && b.Close > 0 {
			if best := leaders["RANK(C)"][b.TradeDate]; best.StockCode == "" || b.Close < best.Close {
				leaders["RANK(C)"][b.TradeDate] = b
			}
			if b.Amount > leaders["AMO()"][b.TradeDate].Amount {
				leaders["AMO()"][b.TradeDate] = b
			}
		}
		bs = append(bs, b)
		calendar[b.TradeDate] = true
		n++
	}
	flush()
	if rows.Err() != nil || n != expected || len(codes) != universe || len(calendar) != 1565 {
		t.Fatal("incomplete panel", rows.Err(), n)
	}
	var days []time.Time
	for d := range calendar {
		days = append(days, d)
	}
	sort.Slice(days, func(i, j int) bool { return days[i].Before(days[j]) })
	return db, p, codes, days, leaders
}

var chainCases = []struct {
	name, expr string
	width      int
}{
	{"BETWEEN", "IFC(BETWEEN(C,L,H),1,0)", 1},
	{"CODE", "IFC(STRCMP(CODE(),'688348'),1,0)", 1},
	{"CODELIKE", "IFC(CODELIKE('000'),1,0)", 1},
	{"CON2STR", "IFC(STRCMP(CON2STR(C,0),'5'),1,0)", 1},
	{"DTPRICE", "DTPRICE(C,0.1)", 1},
	{"FINDSTR", "IFC(FINDSTR(CODE(),'12'),1,0)", 1},
	{"ISVALID", "IFC(ISVALID(C),1,0)", 1},
	{"RANGE", "IFC(RANGE(C,L,H),1,0)", 1},
	{"STR2CON", "STR2CON('5')+C", 1},
	{"STRCAT", "STRLEN(STRCAT('a',CODE()))", 1},
	{"STRCAT6", "STRLEN(STRCAT6('a','b','c','d','e',CODE()))", 1},
	{"STRCMP", "IFC(STRCMP(CON2STR(C,2),CON2STR(O,2)),1,0)", 1},
	{"STRLEN", "STRLEN(CODE())", 1},
	{"STRSPACE", "STRLEN(STRSPACE(CODE()))", 1},
	{"SUBSTR", "IFC(STRCMP(SUBSTR(CODE(),2,2),'00'),1,0)", 1},
	{"TESTSKIP", "TESTSKIP(C<O);C", 1},
	{"VAR2STR", "IFC(STRCMP(VAR2STR(C,0),'5'),1,0)", 1},
	{"VARCAT", "STRLEN(VARCAT(CODE(),'b'))", 1},
	{"VARCAT6", "STRLEN(VARCAT6('a','b','c','d','e',CODE()))", 1},
	{"ZTPRICE", "ZTPRICE(C,0.1)", 1},
	{"AVG", "AVG(C,3)", 3},
	{"BARSSINCEN", "BARSSINCEN(C>O,3)", 3},
	{"BOLL", "BOLL(C,3,2)", 3},
	{"BOLL_MID", "BOLL_MID(C,3,2)", 3},
	{"CCI", "CCI(H,L,C,3)", 3},
	{"COUNT", "COUNT(C>O,3)", 3},
	{"CROSS", "IFC(CROSS(C,O),1,0)", 3},
	{"CROSSDOWN", "IFC(CROSSDOWN(C,O),1,0)", 3},
	{"DOWNNDAY", "IFC(DOWNNDAY(C,2),1,0)", 3},
	{"EVERY", "IFC(EVERY(C>O,3),1,0)", 3},
	{"EXIST", "IFC(EXIST(C>O,2),1,0)", 3},
	{"FINDHIGH", "FINDHIGH(C,1,2,1)", 3},
	{"FINDHIGHBARS", "FINDHIGHBARS(C,1,2,2)", 3},
	{"FINDLOW", "FINDLOW(C,1,2,1)", 3},
	{"FINDLOWBARS", "FINDLOWBARS(C,1,2,1)", 3},
	{"HHV", "HHV(C,3)", 3},
	{"HHVBARS", "HHVBARS(C,3)", 3},
	{"HHVLLV", "HHVLLV(C,0,2,1)", 3},
	{"HOD", "HOD(C,3)", 3},
	{"LLV", "LLV(C,3)", 3},
	{"LLVBARS", "LLVBARS(C,3)", 3},
	{"LOD", "LOD(C,3)", 3},
	{"LONGCROSS", "IFC(LONGCROSS(C,O,2),1,0)", 3},
	{"MA", "MA(C,3)", 3},
	{"MULAR", "MULAR(C,3)", 3},
	{"NDAY", "IFC(NDAY(C,O,2),1,0)", 3},
	{"REF", "REF(C,2)", 3},
	{"REFDATE", "REFDATE(C,1240103)", 1},
	{"REFV", "REFV(C,2)", 3},
	{"ROC", "ROC(C,2)", 3},
	{"SUM", "SUM(C,3)", 3},
	{"TFILT", "TFILT(C,1200101,0,1240103,0)", 1},
	{"TR", "TR(H,L,C)", 3},
	{"UPDOWN", "UPDOWN(C)", 3},
	{"UPNDAY", "IFC(UPNDAY(C,2),1,0)", 3},
	{"WMA", "WMA(C,3)", 3},
	{"WR", "WR(H,L,C,3)", 3},
	{"EXISTR", "IFC(EXISTR(C>O,2,1),1,0)", 3},
	{"LAST", "IFC(LAST(C>O,2,1),1,0)", 3},
}

func TestRemainingChain(t *testing.T) {
	db, p, codes, days, _ := chainInputs(t)
	for _, tc := range chainCases {
		t.Run(tc.name, func(t *testing.T) {
			r := runPanelChain(t, p, codes, days, tc.expr)
			if len(r.Snapshots) != len(days) || r.Report == nil {
				t.Fatal("missing report")
			}
			verifyLedger(t, db, r, days)
			t.Log("orders", len(r.Orders), "trades", len(r.Trades), "snapshots", len(r.Snapshots))
		})
	}
}

// Both amount variants are derived from the same versioned OHLCVA rows.
// These checks do not cover the separate limit-price variants (26 and 27).
func TestAmountPanel(t *testing.T) {
	runPanel(t, 3, map[string]func([]marketdata.Bar) float64{
		"DYNAINFO(93)": func(b []marketdata.Bar) float64 { return b[1].Amount },
		"DYNAINFO(94)": func(b []marketdata.Bar) float64 { return b[2].Amount + b[1].Amount + b[0].Amount },
	})
	if os.Getenv("QL_CASH_PANEL") != "1" {
		return
	}
	db, p, codes, days, _ := chainInputs(t)
	for _, expr := range []string{"DYNAINFO(94)", "DYNAINFO(93)"} {
		t.Run(expr, func(t *testing.T) {
			r := runPanelChain(t, p, codes, days, expr)
			if len(r.Snapshots) != len(days) || len(r.Trades) == 0 || r.Report == nil {
				t.Fatal("incomplete amount chain")
			}
			verifyLedger(t, db, r, days)
			t.Log("orders", len(r.Orders), "trades", len(r.Trades), "snapshots", len(r.Snapshots))
		})
	}
}

func diagnosticHaltQuery() string {
	haltQuery := "select code,d from checks where stops=1 and misc=0 and trading is not true and verdict is distinct from 'CONFLICT'"
	if os.Getenv("QL_ISSUER_DIAGNOSTIC") == "1" {
		// Retrospective suspension interval only. CNInfo 1207458442 and
		// 1214289874 establish the interruption and first day back.
		// CNInfo 1207689465 and 1207687963 confirm one day each.
		// 1207863758 and 1207889759 bound the interruption for 000612.
		haltQuery += " union select code,d from checks where ((code='000670' and d between '2020-03-20' and '2022-08-19') or (code in ('600255','000408') and d='2020-04-30') or (code='000612' and d between '2020-05-27' and '2020-06-02')) and stops=0 and misc=0 and trading is not true and verdict is distinct from 'CONFLICT'"
	}
	// Issuer resumption notices 832171 (2023-100) and 831526
	// (2023-095). Current codes changed. Diagnostic only.
	// 000155 (2020-024, 2020-029) covers the previous six
	// uncovered sessions before the June suspension feed begins.
	if os.Getenv("QL_BSE_DIAGNOSTIC") == "1" {
		haltQuery += " union select code,d from checks where ((code in ('920171','920526') and d between '2023-11-28' and '2023-11-30') or (code='000155' and d between '2020-05-25' and '2020-06-01')) and stops=0 and misc=0 and trading is not true and verdict is distinct from 'CONFLICT'"
	}
	return haltQuery
}
