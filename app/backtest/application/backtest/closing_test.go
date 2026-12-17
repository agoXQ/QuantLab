package backtest

import (
	"math"
	"testing"
	"time"

	"github.com/agoXQ/QuantLab/app/backtest/domain/portfolio"
	"github.com/agoXQ/QuantLab/app/backtest/domain/trade"
	vo "github.com/agoXQ/QuantLab/app/backtest/domain/valueobject"
)

func TestCycleFromFills(t *testing.T) {
	b := closeBook{peak: 3750, positions: map[string]*cycle{}}
	d := time.Date(2025, 1, 8, 0, 0, 0, 0, time.UTC)
	p := portfolio.New(1, 2802)
	fill := func(i int, side vo.OrderSide, qty int64, price, fee float64) {
		f := &trade.Trade{StockCode: "A", Side: side, Quantity: qty, Price: price, Commission: fee}
		b.fill(f, i, d.AddDate(0, 0, i))
		p.ApplyTrade(f)
	}
	if !math.IsNaN(b.mark(p.Snapshot(d), 0, nil, nil).Value("A", "HOLD_DAYS")) {
		t.Fatal("rejection cannot open cycle")
	}
	fill(0, vo.OrderSideBuy, 100, 10, 0)
	b.mark(p.Snapshot(d), 0, nil, nil)
	b.mark(p.Snapshot(d.AddDate(0, 0, 1)), 1, nil, nil)
	fill(2, vo.OrderSideBuy, 100, 12, 2)
	v := b.mark(p.Snapshot(d.AddDate(0, 0, 2)), 2, nil, nil)
	for name, want := range map[string]float64{"AVG_COST": 11.01, "ENTRY_PRICE": 10, "ENTRY_DATE": 20250108, "AVAILABLE_QTY": 100, "POSITION_QTY": 200, "POSITION_WEIGHT": .8, "CASH": 600, "PORTFOLIO_DD": .2} {
		if got := v.Value("A", name); math.IsNaN(got) || math.Abs(got-want) > 1e-9 {
			t.Errorf("%s %f want %f", name, got, want)
		}
	}
	fill(3, vo.OrderSideSell, 100, 13, 1)
	after := b.mark(p.Snapshot(d.AddDate(0, 0, 5)), 3, nil, nil)
	if after.Value("A", "HOLD_DAYS") != 4 || after.Value("A", "AVG_COST") != 11.01 || v.Value("A", "POSITION_QTY") != 200 {
		t.Fatal("partial or immutable")
	}
	fill(4, vo.OrderSideSell, 100, 13, 1)
	if b.mark(p.Snapshot(d), 4, nil, nil).Value("A", "POSITION_QTY") != 0 {
		t.Fatal("quantity")
	}
	fill(5, vo.OrderSideBuy, 100, 14, 1)
	reopened := b.mark(p.Snapshot(d), 5, nil, nil)
	if reopened.Value("A", "HOLD_DAYS") != 1 || reopened.Value("A", "AVG_COST") != 14.01 || reopened.Value("A", "AVAILABLE_QTY") != 0 {
		t.Fatal("reopened")
	}
}
func TestRepeatedClosingRead(t *testing.T) {
	b := closeBook{peak: 10000, positions: map[string]*cycle{}}
	p := portfolio.New(1, 10000)
	d := time.Date(2025, 1, 8, 0, 0, 0, 0, time.UTC)
	f := &trade.Trade{StockCode: "A", Side: vo.OrderSideBuy, Quantity: 100, Price: 10, Commission: 2}
	b.fill(f, 1, d)
	p.ApplyTrade(f)
	for range 2 {
		v := b.mark(p.Snapshot(d), 1, nil, nil)
		if v.Value("A", "AVAILABLE_QTY") != 0 {
			t.Errorf("unlocked on repeated observation: %v", v)
		}
	}
}

func TestClosingAfterDelisting(t *testing.T) {
	b := closeBook{positions: map[string]*cycle{"A": {qty: 100, cost: 50}}}
	b.mark(portfolio.Snapshot{}, 2, nil, nil)
	if b.positions["A"] != nil {
		t.Error("stale position after settlement")
	}
}

type shareBasis float64

func (f shareBasis) ShareFactor() float64 { return float64(f) }
func TestSplitBeforeAdditionalFill(t *testing.T) {
	c := &cycle{factor: 1, qty: 100, cost: 10, price: 10, peak: 12, low: 9, high: 13}
	b := closeBook{positions: map[string]*cycle{"A": c}}
	for range 2 {
		c.syncFactor(shareBasis(2), 200)
	}
	b.fill(&trade.Trade{StockCode: "A", Side: vo.OrderSideBuy, Quantity: 100, Price: 8}, 2, time.Now())
	if c.qty != 300 || c.cost != 6 || c.price != 5 || c.peak != 6 || c.high != 6.5 || c.low != 4.5 {
		t.Fatal(c)
	}
}
