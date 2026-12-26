package tests

import (
	"context"
	"math"
	"testing"
	"time"

	appBacktest "github.com/agoXQ/QuantLab/app/backtest/application/backtest"
	"github.com/agoXQ/QuantLab/app/backtest/domain/backtestjob"
	domevent "github.com/agoXQ/QuantLab/app/backtest/domain/event"
	domexec "github.com/agoXQ/QuantLab/app/backtest/domain/executor"
	dommarket "github.com/agoXQ/QuantLab/app/backtest/domain/marketdata"
	domqueue "github.com/agoXQ/QuantLab/app/backtest/domain/queue"
	"github.com/agoXQ/QuantLab/app/backtest/domain/valueobject"
	infraEvent "github.com/agoXQ/QuantLab/app/backtest/infrastructure/event"
	infraMarketData "github.com/agoXQ/QuantLab/app/backtest/infrastructure/marketdata"
	infraMatching "github.com/agoXQ/QuantLab/app/backtest/infrastructure/matching"
	infraMemQueue "github.com/agoXQ/QuantLab/app/backtest/infrastructure/queue/memory"
	infraMemory "github.com/agoXQ/QuantLab/app/backtest/infrastructure/repository/memory"
	infraStrategy "github.com/agoXQ/QuantLab/app/backtest/infrastructure/strategy"
	infraWorker "github.com/agoXQ/QuantLab/app/backtest/infrastructure/worker"

	appFormula "github.com/agoXQ/QuantLab/app/formula/application/formula"
	domainInd "github.com/agoXQ/QuantLab/app/formula/domain/indicators"
	formulaSeries "github.com/agoXQ/QuantLab/app/formula/domain/series"
	formulaDataport "github.com/agoXQ/QuantLab/app/formula/infrastructure/dataport"
	formulaInfraEval "github.com/agoXQ/QuantLab/app/formula/infrastructure/evaluator"
	formulaInfraFunc "github.com/agoXQ/QuantLab/app/formula/infrastructure/function"
	formulaInfraInd "github.com/agoXQ/QuantLab/app/formula/infrastructure/indicators"
	formulaInfraLexer "github.com/agoXQ/QuantLab/app/formula/infrastructure/lexer"
	formulaInfraOpt "github.com/agoXQ/QuantLab/app/formula/infrastructure/optimizer"
	formulaInfraParser "github.com/agoXQ/QuantLab/app/formula/infrastructure/parser"
	formulaInfraPlanner "github.com/agoXQ/QuantLab/app/formula/infrastructure/planner"
	formulaInfraVal "github.com/agoXQ/QuantLab/app/formula/infrastructure/validator"
	formulaInfraVar "github.com/agoXQ/QuantLab/app/formula/infrastructure/variable"
)

// fixture wires the same dependency graph the production servicecontext
// builds, but with in-memory adapters so the test stays sandbox-friendly.
type fixture struct {
	svc      appBacktest.Service
	provider *infraMarketData.InMemory
	formula  *formulaDataport.InMemory
	executor domexec.StrategyExecutor
	clock    time.Time
	deps     appBacktest.Dependencies
	// queue / pool are populated by enableAsync and torn down by t.Cleanup.
	queue domqueue.Queue
	pool  *infraWorker.Pool
}

func fixtureExecutor(formulaPort *formulaDataport.InMemory, library domainInd.Library) domexec.StrategyExecutor {
	funcReg := formulaInfraFunc.NewRegistry()
	varReg := formulaInfraVar.NewRegistry()
	formulaSvc := appFormula.NewService(
		formulaInfraLexer.NewLexer(),
		formulaInfraParser.NewParser(funcReg, varReg),
		formulaInfraVal.NewValidator(funcReg, varReg),
		formulaInfraOpt.NewOptimizer(),
		formulaInfraPlanner.NewPlanner(),
		funcReg,
	)
	evaluator := formulaInfraEval.New(library, varReg)
	evalSvc := appFormula.NewEvaluatorService(formulaSvc, evaluator)
	return infraStrategy.NewFormulaExecutor(evalSvc, formulaPort)

}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	clock := time.Date(2024, 6, 28, 15, 0, 0, 0, time.UTC)
	now := func() time.Time { return clock }

	publisher := infraEvent.Noop{}
	provider := infraMarketData.NewInMemory()
	formulaPort := formulaDataport.NewInMemory()

	executor := fixtureExecutor(formulaPort, formulaInfraInd.NewLibrary())

	matching := infraMatching.NewNextOpenEngine(infraMatching.EngineConfig{
		CommissionRate: 0.0003,
		StampDutyRate:  0.001,
		MinCommission:  0,
		SlippageRate:   0,
		Now:            now,
	})

	deps := appBacktest.Dependencies{
		Jobs:       infraMemory.NewJobRepository(),
		Orders:     infraMemory.NewOrderRepository(),
		Trades:     infraMemory.NewTradeRepository(),
		Portfolios: infraMemory.NewPortfolioRepository(),
		Reports:    infraMemory.NewReportRepository(),
		Executor:   executor,
		Matching:   matching,
		MarketData: provider,
		Publisher:  publisher,
		Clock:      now,
	}
	svc := appBacktest.NewService(deps)

	fx := &fixture{svc: svc, provider: provider, formula: formulaPort, executor: executor, clock: clock, deps: deps}
	t.Cleanup(func() { fx.shutdown() })
	return fx
}

// enableAsync attaches a queue + worker pool to the fixture so tests can
// exercise Submit / Cancel / RunQueued. The same repositories survive
// across calls because we hand the existing Dependencies to the new
// service instance, which keeps any jobs created before enableAsync
// visible to the worker.
func (fx *fixture) enableAsync(t *testing.T, workers int) {
	t.Helper()
	q := infraMemQueue.New(8)
	deps := fx.deps
	deps.Queue = q
	fx.svc = appBacktest.NewService(deps)
	pool := infraWorker.New(q, asyncRunner{svc: fx.svc}, infraWorker.Config{Workers: workers})
	pool.Start(context.Background())
	fx.queue = q
	fx.pool = pool
}

// asyncRunner adapts the application Service to the worker pool's Runner
// port without forcing the application package to import infrastructure.
type asyncRunner struct {
	svc appBacktest.Service
}

func (a asyncRunner) RunQueued(ctx context.Context, jobID int64) error {
	return a.svc.RunQueued(ctx, jobID)
}

// shutdown stops the worker pool / queue if the test enabled them.
func (fx *fixture) shutdown() {
	if fx.pool != nil {
		fx.pool.Stop()
	}
	if fx.queue != nil {
		_ = fx.queue.Close()
	}
}

// daily builds n consecutive UTC trading-day timestamps starting at start.
func daily(start time.Time, n int) []time.Time {
	out := make([]time.Time, n)
	for i := 0; i < n; i++ {
		out[i] = start.AddDate(0, 0, i)
	}
	return out
}

// linearBars generates closes that grow linearly so MA crosses are easy
// to predict, with open == close to keep slippage out of the picture.
func linearBars(days []time.Time, base, slope float64) []dommarket.Bar {
	bars := make([]dommarket.Bar, len(days))
	for i, d := range days {
		px := base + slope*float64(i)
		bars[i] = dommarket.Bar{
			TradeDate: d,
			Open:      px,
			High:      px,
			Low:       px,
			Close:     px,
			Volume:    1000,
			Amount:    px * 1000,
		}
	}
	return bars
}

// formulaBars converts a market-data slice into the Formula bar shape so
// the Formula DataPort can answer indicator queries from the same numbers.
func formulaBars(bars []dommarket.Bar) []formulaSeries.Bar {
	out := make([]formulaSeries.Bar, len(bars))
	for i, b := range bars {
		out[i] = formulaSeries.Bar{
			Timestamp: b.TradeDate,
			Open:      b.Open,
			High:      b.High,
			Low:       b.Low,
			Close:     b.Close,
			Volume:    float64(b.Volume),
			Amount:    b.Amount,
		}
	}
	return out
}

func ctxBg() context.Context { return context.Background() }

func TestService_FullRun_FilterFinancials(t *testing.T) {
	fx := newFixture(t)

	start := time.Date(2024, 1, 2, 0, 0, 0, 0, time.UTC)
	calendar := daily(start, 30)
	good := linearBars(calendar, 10, 0.10) // monotonically up
	bad := linearBars(calendar, 20, -0.05) // monotonically down

	fx.provider.SetBars("000001", good)
	fx.provider.SetBars("000002", bad)
	fx.provider.SetCalendar(calendar)

	// Formula port mirrors prices for indicator-based formulas. We rely on
	// financial scalars here so we can also seed PE/ROE.
	fx.formula.SetBars("000001", formulaBars(good))
	fx.formula.SetBars("000002", formulaBars(bad))
	fx.formula.SetFinancials("000001", map[string]float64{"ROE": 22, "PE": 12})
	fx.formula.SetFinancials("000002", map[string]float64{"ROE": 6, "PE": 35})

	created, err := fx.svc.Create(ctxBg(), appBacktest.CreateBacktestRequest{
		UserID:         1,
		Formula:        "ROE > 15 AND PE < 20",
		Universe:       []string{"000001", "000002"},
		InitialCapital: 1_000_000,
		Range: valueobject.DateRange{
			Start: calendar[0],
			End:   calendar[len(calendar)-1],
		},
		Config: backtestjob.Config{
			RebalanceFrequency: valueobject.RebalanceWeekly,
			MaxPositionCount:   2,
		},
	})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if created.Job.Status != valueobject.JobStatusCreated {
		t.Fatalf("expected status CREATED, got %s", created.Job.Status)
	}

	res, err := fx.svc.Run(ctxBg(), created.Job.ID)
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if res.Job.Status != valueobject.JobStatusCompleted {
		t.Fatalf("expected status COMPLETED, got %s", res.Job.Status)
	}
	if res.Report == nil {
		t.Fatal("expected non-nil report")
	}
	if len(res.Snapshots) != len(calendar) {
		t.Fatalf("expected %d snapshots, got %d", len(calendar), len(res.Snapshots))
	}
	if res.Report.TotalReturn <= 0 {
		t.Errorf("expected positive total return for the up-trending stock, got %v", res.Report.TotalReturn)
	}

	// All buys should land on 000001 (ROE filter rejects 000002).
	buyCodes := map[string]int{}
	for _, tr := range res.Trades {
		if tr.Side == valueobject.OrderSideBuy {
			buyCodes[tr.StockCode]++
		}
	}
	if buyCodes["000002"] != 0 {
		t.Errorf("did not expect any BUY on 000002, got %d", buyCodes["000002"])
	}
	if buyCodes["000001"] == 0 {
		t.Errorf("expected at least one BUY on 000001")
	}
}

func TestService_CompletesCalendarFromBars(t *testing.T) {
	fx := newFixture(t)

	start := time.Date(2024, 1, 2, 0, 0, 0, 0, time.UTC)
	calendar := daily(start, 3)
	barDays := daily(start, 6)
	bars := linearBars(barDays, 10, 0.1)

	fx.provider.SetBars("000001", bars)
	fx.provider.SetCalendar(calendar)
	fx.formula.SetBars("000001", formulaBars(bars))

	created, err := fx.svc.Create(ctxBg(), appBacktest.CreateBacktestRequest{
		UserID:         1,
		Formula:        "CLOSE > 0",
		Universe:       []string{"000001"},
		InitialCapital: 100_000,
		Range: valueobject.DateRange{
			Start: barDays[0],
			End:   barDays[len(barDays)-1],
		},
		Config: backtestjob.Config{RebalanceFrequency: valueobject.RebalanceDaily, MaxPositionCount: 1},
	})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	res, err := fx.svc.Run(ctxBg(), created.Job.ID)
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if got := len(res.Snapshots); got != len(barDays) {
		t.Fatalf("expected snapshots from all bar days, got %d want %d", got, len(barDays))
	}
}

func TestService_TradingModeKeepsHoldingsWithoutSellSignal(t *testing.T) {
	fx := newFixture(t)

	start := time.Date(2024, 1, 2, 0, 0, 0, 0, time.UTC)
	calendar := daily(start, 5)
	bars := linearBars(calendar, 10, 0.1)
	fx.provider.SetBars("000001", bars)
	fx.provider.SetCalendar(calendar)
	fx.formula.SetBars("000001", formulaBars(bars))

	created, err := fx.svc.Create(ctxBg(), appBacktest.CreateBacktestRequest{
		UserID:         1,
		Formula:        "CLOSE > 0",
		Universe:       []string{"000001"},
		InitialCapital: 100_000,
		Range:          valueobject.DateRange{Start: calendar[0], End: calendar[len(calendar)-1]},
		Config: backtestjob.Config{
			ExecutionMode:    valueobject.ExecutionModeTrading,
			MaxPositionCount: 1,
			LookbackBars:     5,
		},
	})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	res, err := fx.svc.Run(ctxBg(), created.Job.ID)
	if err != nil {
		t.Fatalf("run: %v", err)
	}

	buyCount := 0
	sellCount := 0
	for _, tr := range res.Trades {
		switch tr.Side {
		case valueobject.OrderSideBuy:
			buyCount++
		case valueobject.OrderSideSell:
			sellCount++
		}
	}
	if buyCount != 1 {
		t.Fatalf("expected one initial BUY, got %d", buyCount)
	}
	if sellCount != 0 {
		t.Fatalf("expected no SELL without sell_rule, got %d", sellCount)
	}
	last := res.Snapshots[len(res.Snapshots)-1]
	if len(last.Positions) != 1 || last.Positions[0].StockCode != "000001" {
		t.Fatalf("expected holding to remain, got %+v", last.Positions)
	}
}

func TestService_UsesJobCostConfigForMatching(t *testing.T) {
	fx := newFixture(t)

	start := time.Date(2024, 1, 2, 0, 0, 0, 0, time.UTC)
	calendar := daily(start, 3)
	bars := linearBars(calendar, 10, 0)
	fx.provider.SetBars("000001", bars)
	fx.provider.SetCalendar(calendar)
	fx.formula.SetBars("000001", formulaBars(bars))

	created, err := fx.svc.Create(ctxBg(), appBacktest.CreateBacktestRequest{
		UserID:         1,
		Formula:        "CLOSE > 0",
		Universe:       []string{"000001"},
		InitialCapital: 100_000,
		Range:          valueobject.DateRange{Start: calendar[0], End: calendar[len(calendar)-1]},
		Config: backtestjob.Config{
			CommissionRate:     0.01,
			SlippageRate:       0.02,
			StampDutyRate:      0.03,
			MinCommission:      7,
			MaxPositionCount:   1,
			RebalanceFrequency: valueobject.RebalanceDaily,
			ExecutionMode:      valueobject.ExecutionModeTrading,
			LookbackBars:       3,
		},
	})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	res, err := fx.svc.Run(ctxBg(), created.Job.ID)
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if len(res.Trades) == 0 {
		t.Fatal("expected at least one trade")
	}
	first := res.Trades[0]
	if first.Side != valueobject.OrderSideBuy {
		t.Fatalf("expected first trade BUY, got %s", first.Side)
	}
	if diff := math.Abs(first.Price - 10.2); diff > 1e-9 {
		t.Fatalf("expected slippage-adjusted price 10.2, got %.6f", first.Price)
	}
	expectedCommission := math.Max(first.GrossAmount()*0.01, 7)
	if diff := math.Abs(first.Commission - expectedCommission); diff > 1e-9 {
		t.Fatalf("expected commission %.6f, got %.6f", expectedCommission, first.Commission)
	}
	if diff := math.Abs(first.Slippage - 0.2*float64(first.Quantity)); diff > 1e-9 {
		t.Fatalf("expected slippage cost from job config, got %.6f", first.Slippage)
	}
	if first.StampDuty != 0 {
		t.Fatalf("expected no stamp duty on BUY, got %.6f", first.StampDuty)
	}
}

func TestService_RunIdempotent(t *testing.T) {
	fx := newFixture(t)

	start := time.Date(2024, 2, 1, 0, 0, 0, 0, time.UTC)
	calendar := daily(start, 10)
	bars := linearBars(calendar, 50, 0.5)
	fx.provider.SetBars("000300", bars)
	fx.provider.SetCalendar(calendar)
	fx.formula.SetBars("000300", formulaBars(bars))
	fx.formula.SetFinancials("000300", map[string]float64{"ROE": 30})

	created, err := fx.svc.Create(ctxBg(), appBacktest.CreateBacktestRequest{
		UserID:         1,
		Formula:        "ROE > 10",
		Universe:       []string{"000300"},
		InitialCapital: 100_000,
		Range:          valueobject.DateRange{Start: calendar[0], End: calendar[len(calendar)-1]},
	})
	if err != nil {
		t.Fatalf("create: %v", err)
	}

	first, err := fx.svc.Run(ctxBg(), created.Job.ID)
	if err != nil {
		t.Fatalf("first run: %v", err)
	}
	second, err := fx.svc.Run(ctxBg(), created.Job.ID)
	if err != nil {
		t.Fatalf("second run: %v", err)
	}
	if first.Report == nil || second.Report == nil {
		t.Fatalf("expected non-nil reports on both runs")
	}
	if first.Report.FinalAsset != second.Report.FinalAsset {
		t.Errorf("expected idempotent final_asset, got %v vs %v",
			first.Report.FinalAsset, second.Report.FinalAsset)
	}
}

func TestService_ValidationErrors(t *testing.T) {
	fx := newFixture(t)
	cases := []struct {
		name string
		req  appBacktest.CreateBacktestRequest
	}{
		{name: "missing formula", req: appBacktest.CreateBacktestRequest{
			UserID: 1, Universe: []string{"000001"}, InitialCapital: 1, Range: valueobject.DateRange{Start: time.Now(), End: time.Now()},
		}},
		{name: "missing universe", req: appBacktest.CreateBacktestRequest{
			UserID: 1, Formula: "ROE > 0", InitialCapital: 1, Range: valueobject.DateRange{Start: time.Now(), End: time.Now()},
		}},
		{name: "zero capital", req: appBacktest.CreateBacktestRequest{
			UserID: 1, Formula: "ROE > 0", Universe: []string{"000001"}, Range: valueobject.DateRange{Start: time.Now(), End: time.Now()},
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := fx.svc.Create(ctxBg(), tc.req); err == nil {
				t.Fatalf("expected error for %s", tc.name)
			}
		})
	}
}

// recordingPublisher captures every published event so tests can assert on
// the lifecycle envelope.
type recordingPublisher struct{ events []domevent.Event }

func (r *recordingPublisher) Publish(_ context.Context, e domevent.Event) error {
	r.events = append(r.events, e)
	return nil
}

func TestService_PublishesLifecycleEvents(t *testing.T) {
	fx := newFixture(t)
	rec := &recordingPublisher{}

	// Rebuild service with the recording publisher; everything else
	// reuses the fixture's wiring.
	fx.svc = appBacktest.NewService(appBacktest.Dependencies{
		Jobs:       infraMemory.NewJobRepository(),
		Orders:     infraMemory.NewOrderRepository(),
		Trades:     infraMemory.NewTradeRepository(),
		Portfolios: infraMemory.NewPortfolioRepository(),
		Reports:    infraMemory.NewReportRepository(),
		Executor:   nil, // will be patched below
		Matching:   infraMatching.NewNextOpenEngine(infraMatching.EngineConfig{}),
		MarketData: fx.provider,
		Publisher:  rec,
		Clock:      func() time.Time { return fx.clock },
	})

	created, err := fx.svc.Create(ctxBg(), appBacktest.CreateBacktestRequest{
		UserID:         1,
		Formula:        "ROE > 0",
		Universe:       []string{"000001"},
		InitialCapital: 100_000,
		Range:          valueobject.DateRange{Start: fx.clock, End: fx.clock.AddDate(0, 0, 5)},
	})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if created.Job.Status != valueobject.JobStatusCreated {
		t.Fatalf("expected created, got %s", created.Job.Status)
	}
	if len(rec.events) != 1 || rec.events[0].EventType != domevent.EventBacktestCreated {
		t.Fatalf("expected BacktestCreated event, got %+v", rec.events)
	}
}

func TestService_TDXStatefulSignalsReplay(t *testing.T) {
	fx := newFixture(t)
	days := daily(time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC), 8)
	bars := linearBars(days, 10, 0)
	for i, c := range []float64{10, 11, 12, 13, 10, 9, 8, 7} {
		bars[i].Close = c
		bars[i].High = max(c, bars[i].Open)
		bars[i].Low = min(c, bars[i].Open)
	}
	fx.provider.SetBars("000001", bars)
	fx.provider.SetCalendar(days)
	fx.formula.SetBars("000001", formulaBars(bars))

	ctx := context.Background()
	buy := "TFILTER(UPNDAY(C,2),DOWNNDAY(C,2),1)>0"
	sell := "TFILTER(UPNDAY(C,2),DOWNNDAY(C,2),2)>0"
	job, err := fx.svc.Create(ctx, appBacktest.CreateBacktestRequest{
		UserID: 1, Formula: buy, FormulaProfile: "tdx_daily_v1",
		Universe: []string{"000001"}, InitialCapital: 100000,
		Range:  valueobject.DateRange{Start: days[0], End: days[len(days)-1]},
		Config: backtestjob.Config{RebalanceFrequency: valueobject.RebalanceDaily, MaxPositionCount: 1, LookbackBars: 10, BuyRule: buy, SellRule: sell},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := fx.svc.Run(ctx, job.Job.ID); err != nil {
		t.Fatal(err)
	}
	snaps, err := fx.svc.GetSnapshots(ctx, job.Job.ID)
	if err != nil || len(snaps) != len(days) {
		t.Fatalf("snapshot count: %d (%v)", len(snaps), err)
	}
	for i, snap := range snaps {
		// The open after the second up day fills the entry. The open after
		// the second down day fills the exit.
		if (len(snap.Positions) > 0) != (i >= 3 && i < 6) {
			t.Errorf("%s: unexpected positions %+v", days[i].Format(time.DateOnly), snap.Positions)
		}
	}
}

func TestService_TDXControlSkipsOnlyCurrentStockAndDay(t *testing.T) {
	fx := newFixture(t)
	days := daily(time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC), 5)
	for code, closes := range map[string][]float64{
		"000001": {9, 11, 12, 13, 14},
		"000002": {9, 8, 7, 6, 5},
	} {
		bars := linearBars(days, 10, 0)
		for i, closePrice := range closes {
			bars[i].Close = closePrice
			bars[i].High, bars[i].Low = max(closePrice, bars[i].Open), min(closePrice, bars[i].Open)
		}
		fx.provider.SetBars(code, bars)
		fx.formula.SetBars(code, formulaBars(bars))
	}
	fx.provider.SetCalendar(days)
	ctx := context.Background()
	job, err := fx.svc.Create(ctx, appBacktest.CreateBacktestRequest{
		UserID: 1, Formula: "IFC(C<O,TESTSKIP(TRUE),C>0)", FormulaProfile: "tdx_daily_v1",
		Universe: []string{"000002", "000001"}, InitialCapital: 100000,
		Range:  valueobject.DateRange{Start: days[0], End: days[len(days)-1]},
		Config: backtestjob.Config{RebalanceFrequency: valueobject.RebalanceDaily, MaxPositionCount: 1, LookbackBars: 5},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := fx.svc.Run(ctx, job.Job.ID); err != nil {
		t.Fatal(err)
	}
	snaps, err := fx.svc.GetSnapshots(ctx, job.Job.ID)
	if err != nil || len(snaps) != len(days) {
		t.Fatalf("snapshot count: %d (%v)", len(snaps), err)
	}
	for i, snap := range snaps {
		if i < 2 {
			if len(snap.Positions) != 0 {
				t.Errorf("%s: early position: %+v", days[i].Format(time.DateOnly), snap.Positions)
			}
		} else if len(snap.Positions) != 1 || snap.Positions[0].StockCode != "000001" {
			t.Errorf("%s: unexpected positions: %+v", days[i].Format(time.DateOnly), snap.Positions)
		}
	}
}

func TestService_TDXStringSignalReplaysPreviousTradingBar(t *testing.T) {
	fx := newFixture(t)
	days := daily(time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC), 5)
	bars := linearBars(days, 10, 1)
	fx.provider.SetCalendar(days)
	fx.provider.SetBars("000001", bars)
	fx.formula.SetBars("000001", formulaBars(bars))

	ctx := context.Background()
	job, err := fx.svc.Create(ctx, appBacktest.CreateBacktestRequest{
		UserID: 1, Formula: "STRCMP(REF(VAR2STR(C,0),1),'11')", FormulaProfile: "tdx_daily_v1",
		Universe: []string{"000001"}, InitialCapital: 100000,
		Range:  valueobject.DateRange{Start: days[0], End: days[len(days)-1]},
		Config: backtestjob.Config{RebalanceFrequency: valueobject.RebalanceDaily, MaxPositionCount: 1, LookbackBars: 5},
	})
	if err != nil {
		t.Fatal(err)
	}
	out, err := fx.svc.Run(ctx, job.Job.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Snapshots) != len(days) {
		t.Fatalf("snapshot count was %d", len(out.Snapshots))
	}
	for i, snap := range out.Snapshots {
		if (len(snap.Positions) != 0) != (i >= 3) {
			t.Errorf("unexpected positions on %s: %+v", days[i].Format(time.DateOnly), snap.Positions)
		}
	}
}

type accountSnapshotLookup func(context.Context, int64) (string, error)

func (f accountSnapshotLookup) LatestAccountSnapshot(ctx context.Context, owner int64) (string, error) {
	return f(ctx, owner)
}

func TestBacktestPinsAccountSnapshotForCallerAndProfile(t *testing.T) {
	fx := newFixture(t)
	var callers []int64
	revision := "0"
	deps := fx.deps
	deps.AccountSnapshots = accountSnapshotLookup(func(_ context.Context, owner int64) (string, error) {
		callers = append(callers, owner)
		return revision, nil
	})
	svc := appBacktest.NewService(deps)
	req := appBacktest.CreateBacktestRequest{UserID: 71, Formula: "C > 0",
		Universe: []string{"600001.SH"}, InitialCapital: 100_000,
		Range: valueobject.DateRange{Start: fx.clock.AddDate(0, 0, -1), End: fx.clock}}
	req.FormulaProfile = "quantlab_v1"
	if _, err := svc.Create(context.Background(), req); err == nil || len(callers) != 0 {
		t.Fatalf("retired profile reached account snapshots: %v, callers %v", err, callers)
	}
	req.FormulaProfile = ""
	first, err := svc.Create(context.Background(), req)
	if err != nil || first.Job.AccountSnapshotID != "0" || len(callers) != 1 || callers[0] != req.UserID {
		t.Fatalf("missing pinned empty snapshot: %+v, callers %v (%v)", first, callers, err)
	}
	revision = "24"
	second, err := svc.Create(context.Background(), req)
	if err != nil || second.Job.AccountSnapshotID != revision {
		t.Fatalf("missing pinned updated snapshot: %+v (%v)", second, err)
	}
	saved, err := svc.Get(context.Background(), first.Job.ID)
	if err != nil || saved.AccountSnapshotID != "0" {
		t.Fatalf("new account data changed an existing job: %+v (%v)", saved, err)
	}
}
