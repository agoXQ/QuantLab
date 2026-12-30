package backtest

import (
	"context"
	"errors"
	"github.com/agoXQ/QuantLab/pkg/replaydata"
	"math"
	"time"

	"github.com/agoXQ/QuantLab/app/backtest/domain/backtestjob"
	"github.com/agoXQ/QuantLab/app/backtest/domain/decision"
	"github.com/agoXQ/QuantLab/app/backtest/domain/executor"
	"github.com/agoXQ/QuantLab/app/backtest/domain/marketdata"
	"github.com/agoXQ/QuantLab/app/backtest/domain/matching"
	"github.com/agoXQ/QuantLab/app/backtest/domain/order"
	"github.com/agoXQ/QuantLab/app/backtest/domain/portfolio"
	"github.com/agoXQ/QuantLab/app/backtest/domain/trade"
	"github.com/agoXQ/QuantLab/app/formula/domain/trading"
)

// ForwardState is the resumable boundary between two exchange events.
// Keep the close-time position cycle and decision budget independent.
type ForwardState struct {
	Filters  *replaydata.FilterRun `json:",omitempty"`
	Port     *portfolio.Portfolio
	Pending  []*order.Order
	Book     decision.Book
	Peak     float64
	Rotation []string
	Retiring map[string]bool
	Caps     map[string]float64
	Last     time.Time
	Sessions int
	Cycles   map[string]PositionCycle
}
type PositionCycle struct {
	Entry                           time.Time
	Price, High, Peak, Factor, Cost float64
	Low, Best, Worst                uint64 // preserve +/-Inf before the first mark
	First, LockedAt                 int
	Qty, Locked                     int64
}

func (a *ForwardState) closing() *closeBook {
	b := &closeBook{peak: a.Peak, positions: map[string]*cycle{}}
	for k, v := range a.Cycles {
		b.positions[k] = &cycle{entry: v.Entry, price: v.Price, high: v.High, peak: v.Peak, factor: v.Factor, cost: v.Cost, low: math.Float64frombits(v.Low), best: math.Float64frombits(v.Best), worst: math.Float64frombits(v.Worst), first: v.First, lockedAt: v.LockedAt, qty: v.Qty, locked: v.Locked}
	}
	return b
}

func (a *ForwardState) save(b *closeBook, r *decisionRun) {
	a.Cycles = map[string]PositionCycle{}
	for k, c := range b.positions {
		a.Cycles[k] = PositionCycle{c.entry, c.price, c.high, c.peak, c.factor, c.cost, math.Float64bits(c.low), math.Float64bits(c.best), math.Float64bits(c.worst), c.first, c.lockedAt, c.qty, c.locked}
	}
	a.Book = r.book
	a.Peak = max(r.peak, b.peak)
	a.Rotation = r.rotation
	a.Retiring = r.retiring
	a.Caps = r.caps
}

func (a *ForwardState) resume(j *backtestjob.BacktestJob) *decisionRun {
	r := newDecisionRun(j)
	if a.Book != nil {
		r.book = a.Book
	}
	r.peak = max(a.Peak, j.InitialCapital)
	r.rotation = a.Rotation
	r.retiring = a.Retiring
	r.caps = a.Caps
	if !a.Last.IsZero() {
		r.scheduled(a.Last)
	}
	return r
}

func (a *ForwardState) Close(ctx context.Context, j *backtestjob.BacktestJob, day time.Time, bars map[string][]marketdata.Bar, ex executor.StrategyExecutor) error {
	// Match replayDataPort daily dates. Shanghai midnight precedes UTC date rows by eight hours.
	day = normalizeDate(day)
	if !day.After(a.Last) || len(a.Pending) > 0 {
		return errors.New("out of sequence close")
	}
	if j.Config.DecisionPolicy == nil {
		j.Config.DecisionPolicy = &backtestjob.DecisionPolicy{Version: 1}
		j.Config.Normalize()
	}
	if !j.Config.ValidPolicy() {
		return errors.New("invalid policy")
	}
	idx := indexBars(bars)
	prices := map[string]float64{}
	closesAt(idx, bars, day, prices)
	a.Port.MarkToMarket(prices)
	ctx = replaydata.With(ctx, j.Config.ReplayData)
	if j.Config.FilterMode != "" || a.Filters != nil {
		if j.Config.FilterMode != replaydata.RunStart {
			return errors.New("unknown FILTER mode")
		}
		if a.Sessions == 0 && a.Last.IsZero() && a.Filters == nil && day.Format(time.DateOnly) >= j.Config.FilterStart {
			a.Filters = replaydata.NewFilterRun(j.Config.FilterStart, j.Config.DependencyDigest)
			a.Filters.Keep = j.Config.FilterBars
		}
		if err := a.Filters.Check(j.Config.FilterStart, j.Config.DependencyDigest); err != nil {
			return err
		}
		if a.Filters.Keep != j.Config.FilterBars {
			return errors.New("FILTER window mismatch")
		}
		ctx = replaydata.WithFilters(ctx, a.Filters)
	}
	b, r := a.closing(), a.resume(j)
	b.peak = r.peak
	view := b.mark(a.Port.Snapshot(day), a.Sessions, idx, bars)
	scope, e := sectionScopeFor(j)
	if e != nil {
		return e
	}
	if e = scope.bind(ctx, j.SectionSource, view, j, day.Format(time.DateOnly)); e != nil {
		return e
	}
	s := service{deps: Dependencies{Executor: ex}}
	result, e := s.decide(trading.With(ctx, view), r, j, a.Port, day, prices, bars)
	if e != nil {
		return e
	}
	a.Pending = result.orders
	a.Last = day
	a.Sessions++
	for i, o := range a.Pending {
		o.ID = int64(a.Sessions)<<32 | int64(i+1)
	}
	a.save(b, r)
	return nil
}

func (a *ForwardState) Open(j *backtestjob.BacktestJob, day time.Time, bars map[string]matching.BarSnapshot, m matching.Engine) ([]*trade.Trade, error) {
	for _, o := range a.Pending {
		v, ok := bars[o.StockCode]
		if !ok || !v.Halted && !(v.Open > 0) {
			return nil, errors.New("opening evidence missing")
		}
	}
	costs, e := matchingCosts(j.Config, day)
	if e != nil {
		return nil, e
	}
	f, _ := m.Match(a.Pending, bars, costs)
	for _, o := range a.Pending {
		if bars[o.StockCode].Halted {
			o.Reason = "halted"
		}
	}
	b, r := a.closing(), a.resume(j)
	if j.Config.DecisionPolicy != nil {
		f, _, e = r.settle(a.Pending, f, a.Port.Cash)
		if e != nil {
			return nil, e
		}
	}
	for _, t := range f {
		a.Port.ApplyTrade(t)
		b.fill(t, a.Sessions, day)
	}
	a.save(b, r)
	a.Pending = nil
	return f, nil
}
