package backtest

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/agoXQ/QuantLab/app/backtest/domain/backtestjob"
	"github.com/agoXQ/QuantLab/app/backtest/domain/decision"
	"github.com/agoXQ/QuantLab/app/backtest/domain/executor"
	"github.com/agoXQ/QuantLab/app/backtest/domain/marketdata"
	"github.com/agoXQ/QuantLab/app/backtest/domain/matching"
	"github.com/agoXQ/QuantLab/app/backtest/domain/order"
	"github.com/agoXQ/QuantLab/app/backtest/domain/portfolio"
	impl "github.com/agoXQ/QuantLab/app/backtest/infrastructure/matching"
	"github.com/agoXQ/QuantLab/pkg/tradingplan"
)

type forwardSignals struct{}

func (forwardSignals) Execute(_ context.Context, r executor.Request) (*executor.Result, error) {
	return &executor.Result{Signals: []executor.Signal{{StockCode: "B", Action: "BUY"}}}, nil
}

func TestForwardPlan(t *testing.T) {
	j := &backtestjob.BacktestJob{ID: 1, Universe: []string{"B"}, Formula: "XG:C>1;", InitialCapital: 100000, Config: backtestjob.DefaultConfig()}
	d := time.Now()
	a := ForwardState{Port: portfolio.New(1, 100000)}
	e := a.Close(context.Background(), j, d, map[string][]marketdata.Bar{"B": {{TradeDate: d, Close: 10, Volume: 10}}}, forwardSignals{})
	if e != nil || len(a.Pending) != 1 || a.Port.Cash != 100000 {
		t.Fatal("expected intent only", a.Pending, e)
	}
}

func TestForwardOpen(t *testing.T) {
	j := &backtestjob.BacktestJob{ID: 1, InitialCapital: 100000, Config: backtestjob.DefaultConfig()}
	a := ForwardState{Port: portfolio.New(1, 100000), Pending: []*order.Order{{JobID: 1, ID: 1, StockCode: "A", Quantity: 100, Side: "SELL"}, {JobID: 1, ID: 2, StockCode: "B", Quantity: 100, Side: "BUY"}}}
	a.Port.Positions["A"] = &portfolio.Position{StockCode: "A", Quantity: 100, CostPrice: 9}
	b := map[string]matching.BarSnapshot{"B": {Open: 10}}
	m := impl.NewNextOpenEngine(impl.EngineConfig{})
	if _, e := a.Open(j, time.Now(), b, m); e == nil {
		t.Fatal("incomplete open must wait")
	}
	b["A"] = matching.BarSnapshot{Halted: true}
	f, e := a.Open(j, time.Now(), b, m)
	if e != nil || len(f) != 1 || a.Port.Cash >= 99000 || a.Port.Position("A") == nil {
		t.Fatal(f, e)
	}
}

func TestForwardResumedSchedule(t *testing.T) {
	for _, staged := range []bool{false, true} {
		j := &backtestjob.BacktestJob{ID: 1, Universe: []string{"B"}, Formula: "C>1", InitialCapital: 100000, Config: backtestjob.DefaultConfig()}
		j.Config.RebalanceFrequency = "weekly"
		if staged {
			j.Config.TradingPlan = &tradingplan.Plan{Version: 2, BuySteps: []*tradingplan.Step{{Ratio: 1}}, MaxPositions: 3, EntryMode: "direct", ExitMode: "external", PositionMode: "equal", Period: "weekly", Rebalance: "weight"}
		}
		j.Config.Normalize()
		d := time.Date(2026, 12, 21, 0, 0, 0, 0, time.UTC)
		a := ForwardState{Port: portfolio.New(1, 100000)}
		if e := a.Close(context.Background(), j, d, map[string][]marketdata.Bar{"B": {{TradeDate: d, Close: 10, Volume: 10}}}, forwardSignals{}); e != nil {
			t.Fatal(e)
		}
		wire, e := json.Marshal(a)
		if e != nil {
			t.Fatal(e)
		}
		var restarted ForwardState
		if e = json.Unmarshal(wire, &restarted); e != nil {
			t.Fatal(e)
		}
		r := restarted.resume(j)
		if r.scheduled(d.AddDate(0, 0, 1)) || !r.scheduled(d.AddDate(0, 0, 7)) || len(restarted.Pending) != 1 {
			t.Fatal("cursor not resumed", staged)
		}
	}
}

type swapSignals struct{}

func (swapSignals) Execute(_ context.Context, r executor.Request) (*executor.Result, error) {
	switch r.Formula {
	case "buy":
		return &executor.Result{Signals: []executor.Signal{{StockCode: "B", Action: "BUY"}}}, nil
	case "sell":
		return &executor.Result{Signals: []executor.Signal{{StockCode: "A", Action: "BUY"}}}, nil
	}
	return &executor.Result{}, nil
}

func TestForwardSwapAndIdle(t *testing.T) {
	d := time.Date(2026, 12, 18, 0, 0, 0, 0, time.UTC)
	j := &backtestjob.BacktestJob{ID: 1, Universe: []string{"A", "B"}, Formula: "buy", InitialCapital: 100000, Config: backtestjob.DefaultConfig()}
	j.Config.SellRule = "sell"
	bars := map[string][]marketdata.Bar{"A": {{TradeDate: d, Close: 10, Volume: 10}}, "B": {{TradeDate: d, Close: 10, Volume: 10}}}
	a := ForwardState{Port: portfolio.New(1, 99000), Book: decision.Book{"A": {Shares: 100, Cost: 1000, Limit: 1000, Stage: 1}}}
	a.Port.Positions["A"] = &portfolio.Position{StockCode: "A", Quantity: 100, CostPrice: 10}
	if e := a.Close(context.Background(), j, d, bars, swapSignals{}); e != nil || len(a.Pending) != 2 || a.Port.Cash != 99000 || a.Port.Position("A") == nil || a.Port.Position("B") != nil {
		t.Fatal(a.Pending, e)
	}
	j.Formula = "idle"
	j.Config.SellRule = ""
	a = ForwardState{Port: portfolio.New(1, 100000)}
	if e := a.Close(context.Background(), j, d, bars, swapSignals{}); e != nil || len(a.Pending) != 0 || a.Last.IsZero() {
		t.Fatal(a.Pending, e)
	}
}
