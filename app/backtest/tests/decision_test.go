package tests

import (
	"context"
	"errors"
	"testing"
	"time"

	app "github.com/agoXQ/QuantLab/app/backtest/application/backtest"
	job "github.com/agoXQ/QuantLab/app/backtest/domain/backtestjob"
	ex "github.com/agoXQ/QuantLab/app/backtest/domain/executor"
	vo "github.com/agoXQ/QuantLab/app/backtest/domain/valueobject"
	queue "github.com/agoXQ/QuantLab/app/backtest/infrastructure/queue/memory"
	memory "github.com/agoXQ/QuantLab/app/backtest/infrastructure/repository/memory"
)

type scriptedDecision struct {
	calls   map[string]int
	signals func(string, int) string
	fail    string
}

func (s *scriptedDecision) Execute(_ context.Context, r ex.Request) (*ex.Result, error) {
	s.calls[r.Formula]++
	if s.fail == r.Formula {
		return nil, errors.New("bad rule")
	}
	out := new(ex.Result)
	for _, c := range s.signals(r.Formula, r.AsOfDate.Day()) {
		out.Signals = append(out.Signals, ex.Signal{StockCode: string(c), Action: ex.SignalBuy, Score: 1})
	}
	return out, nil
}

func replayDecision(t *testing.T, s *scriptedDecision, c job.Config, days int) (*app.RunResult, error) {
	t.Helper()
	fx := newFixture(t)
	fx.deps.Executor = s
	s.calls = map[string]int{}
	svc := app.NewService(fx.deps)
	cal := daily(time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC), days)
	fx.provider.SetCalendar(cal)
	names := []string{"A", "B", "C", "D", "E", "F"}
	for _, code := range names {
		fx.provider.SetBars(code, linearBars(cal, 10, 0))
	}
	created, err := svc.Create(ctxBg(), app.CreateBacktestRequest{UserID: 1, Formula: "select", InitialCapital: 1000000, Universe: names, Range: vo.DateRange{Start: cal[0], End: cal[len(cal)-1]}, Config: c})
	if err != nil {
		t.Fatal(err)
	}
	return svc.Run(ctxBg(), created.Job.ID)
}

func TestDecisionEntry(t *testing.T) {
	s := &scriptedDecision{signals: func(f string, d int) string {
		if f == "select" {
			return "ABC"
		}
		if f == "enter" && d > 1 {
			return "C"
		}
		return ""
	}}
	c := job.Config{MaxPositionCount: 1, BuyRule: "enter", DecisionPolicy: &job.DecisionPolicy{Version: 1}}
	r, err := replayDecision(t, s, c, 5)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Trades) != 1 || r.Trades[0].StockCode != "C" || s.calls["select"] != 2 {
		t.Fatalf("entry or schedule wrong: %+v %v", r.Trades, s.calls)
	}
	s.fail = "enter"
	if _, err = replayDecision(t, s, c, 3); err == nil {
		t.Error("ignored rule error")
	}
	c.DecisionPolicy = nil
	r, err = replayDecision(t, s, c, 5)
	if err != nil || s.calls["select"] != 5 || r.Trades[0].StockCode != "A" {
		t.Fatal("legacy affected", err, s.calls)
	}
}

func TestDecisionFiveStocks(t *testing.T) {
	s := &scriptedDecision{signals: func(f string, d int) string {
		if f == "select" {
			if d >= 5 {
				return "F"
			}
			return "ABCDE"
		}
		if f == "add" {
			return map[int]string{2: "ABD", 3: "AD", 4: "ABD"}[d]
		}
		if f == "exit" && d == 4 {
			return "A"
		}
		if f == "trim" && d == 4 {
			return "D"
		}
		return ""
	}}
	c := job.Config{CommissionRate: 1e-20, SellRule: "exit", DecisionPolicy: &job.DecisionPolicy{Version: 1, MaxPositions: 5, Steps: []float64{.4, .3, .3}, AddRule: "add", TrimRule: "trim", TrimRatio: .5}}
	r, err := replayDecision(t, s, c, 6)
	if err != nil {
		t.Fatal(err)
	}
	// A nonzero fee exceeds each exact full-lot budget. Five initial
	// orders and two retained additions each spend one lot less at day 5.
	if len(r.Trades) == 0 || r.Trades[0].Quantity != 7900 {
		t.Fatal("first step exceeds hard cap")
	}
	if s.calls["select"] != 2 || r.Snapshots[4].Cash != 547000 || len(r.Snapshots[4].Positions) != 4 || r.Snapshots[5].Cash != 468000 {
		t.Fatalf("unexpected cash %v -> %v calls=%v", r.Snapshots[4].Cash, r.Snapshots[5].Cash, s.calls)
	}
}

func TestDecisionRetryIsolation(t *testing.T) {
	fx := newFixture(t)
	s := &scriptedDecision{calls: map[string]int{}, signals: func(f string, d int) string {
		if f == "select" {
			return "A"
		}
		return ""
	}, fail: "exit"}
	fx.deps.Executor = s
	fx.deps.Queue = queue.New(2)
	svc := app.NewService(fx.deps)
	cal := daily(time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC), 4)
	fx.provider.SetCalendar(cal)
	fx.provider.SetBars("A", linearBars(cal, 10, 0))
	c := job.Config{SellRule: "exit", DecisionPolicy: &job.DecisionPolicy{Version: 1, MaxPositions: 1}}
	created, err := svc.Create(ctxBg(), app.CreateBacktestRequest{UserID: 1, Formula: "select", InitialCapital: 100000, Universe: []string{"A"}, Range: vo.DateRange{Start: cal[0], End: cal[3]}, Config: c})
	if err != nil {
		t.Fatal(err)
	}
	id := created.Job.ID
	if _, err = svc.Run(ctxBg(), id); err == nil {
		t.Fatal("missing exit error")
	}
	s.fail = ""
	if _, err = svc.Retry(ctxBg(), id); err != nil {
		t.Fatal(err)
	}
	if _, err = svc.Run(ctxBg(), id); err != nil {
		t.Fatal(err)
	}
	rows, err := fx.deps.Orders.ListByJob(ctxBg(), id)
	if err != nil || len(rows) != 1 {
		t.Fatalf("retry leaked %d orders: %v", len(rows), err)
	}
	copyJob, _ := fx.deps.Jobs.Get(ctxBg(), id)
	copyJob.Config.DecisionPolicy.Steps[0] = .2
	original, _ := fx.deps.Jobs.Get(ctxBg(), id)
	if original.Config.DecisionPolicy.Steps[0] != 1 {
		t.Error("mutable stored policy")
	}
}

func TestDecisionRotation(t *testing.T) {
	s := &scriptedDecision{signals: func(f string, d int) string {
		if f == "rotate" && d == 2 {
			return "A"
		}
		if f == "select" {
			if d == 1 {
				return "A"
			}
			return "B"
		}
		return ""
	}}
	c := job.Config{RebalanceRule: "rotate", DecisionPolicy: &job.DecisionPolicy{Version: 1, MaxPositions: 1, Rebalance: "rotate"}}
	r, err := replayDecision(t, s, c, 5)
	if err != nil || len(r.Trades) != 3 || r.Trades[2].StockCode != "B" || s.calls["select"] != 3 {
		t.Fatal(err, s.calls)
	}
	c.DecisionPolicy.Rebalance = "weight"
	r, err = replayDecision(t, s, c, 5)
	if err != nil || len(r.Trades) != 1 || s.calls["select"] != 1 {
		t.Fatal(err, s.calls)
	}
}

func TestDecisionRealFormulaAndDrawdown(t *testing.T) {
	fx := newFixture(t)
	days := daily(time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC), 6)
	fx.provider.SetCalendar(days)
	bars := linearBars(days, 10, 0)
	for i := 2; i < len(bars); i++ {
		bars[i].Open = 8
		bars[i].Close = 8
		bars[i].Low = 8
		bars[i].High = 8
	}
	fx.provider.SetBars("000001", bars)
	fx.formula.SetBars("000001", formulaBars(bars))
	c := job.Config{BuyRule: "CLOSE > 9", PositionRule: "0.5", DecisionPolicy: &job.DecisionPolicy{Version: 1, MaxPositions: 1, LiquidateDrawdown: .05}}
	created, err := fx.svc.Create(ctxBg(), app.CreateBacktestRequest{UserID: 1, Formula: "CLOSE > 0", InitialCapital: 100000, Universe: []string{"000001"}, Range: vo.DateRange{Start: days[0], End: days[5]}, Config: c})
	if err != nil {
		t.Fatal(err)
	}
	r, err := fx.svc.Run(ctxBg(), created.Job.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Trades) != 2 || r.Trades[0].Quantity != 4900 || r.Orders[1].Reason != "liquidate" || len(r.Snapshots[3].Positions) != 0 {
		t.Fatalf("unexpected trades: %+v %#v", r.Trades, r.Snapshots)
	}
}

func TestDecisionExplainsSkip(t *testing.T) {
	fx := newFixture(t)
	logs := memory.NewExplainRepository()
	fx.deps.Explains = logs
	svc := app.NewService(fx.deps)
	days := daily(time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC), 3)
	fx.provider.SetCalendar(days)
	for i, code := range []string{"000001", "000002"} {
		bars := linearBars(days, 10+float64(i), 0)
		fx.provider.SetBars(code, bars)
		fx.formula.SetBars(code, formulaBars(bars))
	}
	c := job.Config{BuyRule: "CLOSE > 10", DecisionPolicy: &job.DecisionPolicy{Version: 1, MaxPositions: 1}}
	created, err := svc.Create(ctxBg(), app.CreateBacktestRequest{UserID: 1, Formula: "CLOSE>0", InitialCapital: 100000, Universe: []string{"000001", "000002"}, Range: vo.DateRange{Start: days[0], End: days[2]}, Config: c})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Run(ctxBg(), created.Job.ID); err != nil {
		t.Fatal(err)
	}
	rows, err := logs.ListByJob(ctxBg(), created.Job.ID, 5)
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range rows {
		if len(row.SubmittedOrders) > 0 && len(row.BuySignals) == 2 && row.BuySignals[0].Reason == "entry_condition_false" && row.BuySignals[1].Reason == "entry" && row.SubmittedOrders[0].Reason == "entry target=9000" {
			return
		}
	}
	t.Fatalf("missing decision trace %+v", rows[0])
}
