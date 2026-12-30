package tests

import (
	"context"
	"github.com/agoXQ/QuantLab/app/backtest/domain/executor"
	md "github.com/agoXQ/QuantLab/app/backtest/domain/marketdata"
	"github.com/agoXQ/QuantLab/app/formula/domain/trading"
	"testing"
	"time"

	app "github.com/agoXQ/QuantLab/app/backtest/application/backtest"
	job "github.com/agoXQ/QuantLab/app/backtest/domain/backtestjob"
	vo "github.com/agoXQ/QuantLab/app/backtest/domain/valueobject"
	memory "github.com/agoXQ/QuantLab/app/backtest/infrastructure/repository/memory"
)

func TestClosingRuleReplay(t *testing.T) {
	for _, x := range []struct {
		name, rule string
		exit       int
	}{
		{"cycle", "HOLD_DAYS >= 4", 5},
		{"account", "AVAILABLE_QTY>0 AND POSITION_QTY>0 AND AVG_COST>=100 AND ENTRY_PRICE>=100 AND POSITION_WEIGHT>0 AND CASH>=0 AND PORTFOLIO_DD>=0", 3},
		{"peak", "MAX_PROFIT>=0.05 AND DRAWDOWN_FROM_PEAK>0.037 AND DRAWDOWN_FROM_PEAK<0.038 AND MAX_LOSS < -0.019 AND HIGH_SINCE_ENTRY=108 AND LOW_SINCE_ENTRY=97", 4},
	} {
		for _, decision := range []bool{false, true} {
			t.Run(x.name, func(t *testing.T) {
				fx := newFixture(t)
				dates := daily(time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC), 6)
				fx.provider.SetCalendar(dates)
				bars := linearBars(dates, 100, 0)
				bars[1].Close = 98
				bars[1].Low = 97
				bars[2].Close = 106
				bars[2].High = 108
				bars[3].Close = 102
				bars[3].High = 102
				fx.provider.SetBars("000001", bars)
				cfg := job.Config{SellRule: x.rule, MaxPositionCount: 2, CommissionRate: 1e-12, SlippageRate: 1e-12}
				if decision {
					cfg.DecisionPolicy = &job.DecisionPolicy{Version: 1, MaxPositions: 2}
				}
				created, err := fx.svc.Create(ctxBg(), app.CreateBacktestRequest{FormulaProfile: "tdx_daily_v1", UserID: 1, Formula: "CLOSE>0", Universe: []string{"000001"}, InitialCapital: 100001, Range: vo.DateRange{Start: dates[0], End: dates[5]}, Config: cfg})
				if err != nil {
					t.Fatal(err)
				}
				result, err := fx.svc.Run(ctxBg(), created.Job.ID)
				if err != nil {
					t.Fatal(err)
				}
				if len(result.Trades) < 2 || result.Trades[1].Side != vo.OrderSideSell || result.Trades[1].TradeTime.Day() != dates[x.exit].Day() {
					t.Fatalf("exit at %v got %+v", dates[x.exit], result.Trades)
				}
			})
		}
	}
}
func TestRankAtClose(t *testing.T) {
	fx := newFixture(t)
	dates := daily(time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC), 2)
	fx.provider.SetCalendar(dates)
	for i, code := range []string{"000001", "000002", "000003"} {
		fx.provider.SetBars(code, linearBars(dates, []float64{103, 103, 97}[i], 0))
	}
	created, err := fx.svc.Create(ctxBg(), app.CreateBacktestRequest{FormulaProfile: "tdx_daily_v1", UserID: 1, Formula: "RANK(CLOSE)=1 AND PERCENT_RANK(CLOSE)=1 AND UNIVERSE_AVG(CLOSE)=101", Universe: []string{"000001", "000002", "000003"}, InitialCapital: 100000, Range: vo.DateRange{Start: dates[0], End: dates[1]}, Config: job.Config{MaxPositionCount: 3}})
	if err != nil {
		t.Fatal(err)
	}
	result, err := fx.svc.Run(ctxBg(), created.Job.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Trades) != 2 || result.Trades[0].StockCode != "000001" || result.Trades[1].StockCode != "000002" {
		t.Fatalf("%+v", result.Trades)
	}
}

func TestFrozenSectionEvidence(t *testing.T) {
	for _, expr := range []string{"INDUSTRY_RANK(CLOSE)=1 AND INDUSTRY_AVG(CLOSE)=103", "ADVANCE_RATIO()>0.6666 AND ADVANCE_RATIO()<0.6667 AND LIMIT_UP_COUNT()=2 AND RANK(CLOSE)=1", "X:=CLOSE;RANK(X)=1"} {
		fx := newFixture(t)
		dates := daily(time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC), 2)
		fx.provider.SetCalendar(dates)
		for i, code := range []string{"000001", "000002", "000003", "000004"} {
			bars := linearBars(dates, []float64{103, 103, 97, 115}[i], 0)
			for j := range bars {
				bars[j].Industry = []string{"tech", "tech", "retail", "tech"}[i]
				bars[j].PreClose = 100
				bars[j].LimitKnown = true
				bars[j].UpperLimit = 103
				if i == 3 {
					bars[j].Volume = 0
				}
			}
			fx.provider.SetBars(code, bars)
		}
		created, err := seedFrozenJob(fx, app.CreateBacktestRequest{FormulaProfile: "tdx_daily_v1", UserID: 1, Formula: expr, Universe: []string{"000001", "000002", "000003", "000004"}, InitialCapital: 100001, Range: vo.DateRange{Start: dates[0], End: dates[1]}, Config: job.Config{MaxPositionCount: 3}})
		if err != nil {
			t.Fatal(err)
		}
		result, err := fx.svc.Run(ctxBg(), created.Job.ID)
		if err != nil {
			t.Errorf("%s: %v", expr, err)
			continue
		}
		if len(result.Trades) != 2 || result.Trades[0].StockCode != "000001" || result.Trades[1].StockCode != "000002" {
			t.Errorf("%s: %+v", expr, result.Trades)
		}
	}
}
func TestClosingEvidence(t *testing.T) {
	fx := newFixture(t)
	logs := memory.NewExplainRepository()
	fx.deps.Explains = logs
	svc := app.NewService(fx.deps)
	dates := daily(time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC), 4)
	fx.provider.SetCalendar(dates)
	for i, c := range []string{"000001", "000002", "000003"} {
		b := linearBars(dates, 100-float64(i), 0)
		if i == 2 {
			for j := range b {
				b[j].Volume = 0
			}
		}
		fx.provider.SetBars(c, b)
	}
	r, err := svc.Create(ctxBg(), app.CreateBacktestRequest{FormulaProfile: "tdx_daily_v1", UserID: 1, Formula: "RANK(CLOSE)=1", Universe: []string{"000001", "000002", "000003"}, InitialCapital: 100001, Range: vo.DateRange{Start: dates[0], End: dates[3]}, Config: job.Config{MaxPositionCount: 2, SellRule: "HOLD_DAYS>=2"}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = svc.Run(ctxBg(), r.Job.ID); err != nil {
		t.Fatal(err)
	}
	days, err := logs.ListByJob(ctxBg(), r.Job.ID, 10)
	if err != nil || len(days) != 4 {
		t.Fatal(err, len(days))
	}
	for _, d := range days {
		if d.TradeDate.Equal(dates[0]) && (len(d.BuySignals) != 1 || d.BuySignals[0].Context["RANK(CLOSE).sample_size"] != 2 || d.BuySignals[0].Context["RANK(CLOSE).inactive"] != 1) {
			t.Errorf("section evidence: %+v", d.BuySignals)
		}
		if d.TradeDate.Equal(dates[2]) && (len(d.SellSignals) != 1 || d.SellSignals[0].Context["HOLD_DAYS"] != 2 || d.SellSignals[0].ContextUnits["HOLD_DAYS"] != "trading_days") {
			t.Errorf("cycle evidence: %+v", d.SellSignals)
		}
	}
}

type frozenDayProvider struct{ md.Provider }

func (f frozenDayProvider) SectionDay(_ context.Context, day, version string, codes []string) (map[string]trading.Session, error) {
	rows := map[string]trading.Session{}
	for _, code := range codes {
		rows[code] = trading.Session{Reference: 100, Upper: 103, Close: map[string]float64{"000001": 103, "000002": 103, "000003": 97}[code]}
	}
	return rows, nil
}
func TestFrozenSessionAdapter(t *testing.T) {
	fx := newFixture(t)
	fx.deps.MarketData = frozenDayProvider{fx.provider}
	fx.svc = app.NewService(fx.deps)
	dates := daily(time.Date(2025, 1, 2, 0, 0, 0, 0, time.UTC), 2)
	fx.provider.SetCalendar(dates)
	codes := []string{"000001", "000002", "000003"}
	for i, c := range codes {
		fx.provider.SetBars(c, linearBars(dates, []float64{103, 103, 97}[i], 0))
	}
	j, e := seedFrozenJob(fx, app.CreateBacktestRequest{FormulaProfile: "tdx_daily_v1", UserID: 1, Formula: "LIMIT_UP_COUNT()=2 AND ADVANCE_RATIO()>0.66 AND ADVANCE_RATIO()<0.67 AND RANK(CLOSE)=1", Universe: codes, InitialCapital: 100001, Range: vo.DateRange{Start: dates[0], End: dates[1]}, Config: job.Config{MaxPositionCount: 3}})
	if e != nil {
		t.Fatal(e)
	}
	r, e := fx.svc.Run(ctxBg(), j.Job.ID)
	if e != nil {
		t.Fatal(e)
	}
	if len(r.Trades) != 2 {
		t.Fatal(r.Trades)
	}
}

func TestDailyMembershipSections(t *testing.T) {
	fx := newFixture(t)
	d := time.Date(2025, 1, 2, 0, 0, 0, 0, time.UTC)
	req := executor.Request{AsOfDate: d, FormulaProfile: "tdx_daily_v1", Universe: []string{"A", "B", "C", "D", "E"}, Bars: map[string][]md.Bar{}, LookbackBars: 1}
	for i, code := range req.Universe {
		b := linearBars([]time.Time{d}, []float64{103, 103, 97, 300, 400}[i], 0)
		b[0].Industry = "current"
		if code == "D" {
			b[0].Volume = 0
		}
		req.Bars[code] = b
	}
	view := &trading.View{Members: map[string]bool{"A": true, "B": true, "C": true, "D": true}, Industries: map[string]string{"A": "tech", "B": "tech", "C": "finance"}}
	run := func(formula string, want int) {
		t.Helper()
		req.Formula = formula
		out, err := fx.executor.Execute(trading.With(t.Context(), view), req)
		if want < 0 {
			if err == nil {
				t.Error("missing classification accepted")
			}
			return
		}
		if err != nil || len(out.Signals) != want {
			t.Fatalf("%s signals %+v err %v", formula, out, err)
		}
	}
	run("RANK(CLOSE)=3 AND PERCENT_RANK(CLOSE)=0", 1)
	run("INDUSTRY_AVG(CLOSE)=103 AND INDUSTRY_RANK(CLOSE)=1 AND UNIVERSE_AVG(CLOSE)=101", 2)
	delete(view.Industries, "B")
	run("INDUSTRY_RANK(CLOSE)=1", -1)
	view.Members = map[string]bool{"C": true}
	run("PERCENT_RANK(CLOSE)=1", 1)
	view.Members = map[string]bool{}
	run("RANK(CLOSE)=1", 0)
}

// Pre-existing frozen fixtures must still replay after new admissions close.
func seedFrozenJob(fx *fixture, req app.CreateBacktestRequest) (*app.CreateBacktestResult, error) {
	fx.deps.OpenFrozen = func(context.Context, *job.BacktestJob) (md.Provider, error) { return fx.deps.MarketData, nil }
	fx.svc = app.NewService(fx.deps)
	j, e := fx.svc.(interface {
		ResolveInputs(context.Context, app.CreateBacktestRequest) (*job.BacktestJob, error)
	}).ResolveInputs(ctxBg(), req)
	if e != nil {
		return nil, e
	}
	j.Config.SnapshotID = "fixture"
	if e = fx.deps.Jobs.Create(ctxBg(), j); e != nil {
		return nil, e
	}
	return &app.CreateBacktestResult{Job: j}, nil
}
