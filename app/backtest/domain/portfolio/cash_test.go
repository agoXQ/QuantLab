package portfolio

import (
	"math/rand"
	"testing"
	"time"

	m "github.com/agoXQ/QuantLab/app/backtest/domain/matching"
	"github.com/agoXQ/QuantLab/app/backtest/domain/order"
	vo "github.com/agoXQ/QuantLab/app/backtest/domain/valueobject"
)

func intent(id int64, code string, n int64) *order.Order {
	return &order.Order{ID: id, JobID: 1, StockCode: code, Quantity: n, Side: vo.OrderSideBuy, Status: vo.OrderStatusPending}
}
func TestLotBoundaries(t *testing.T) {
	rng := rand.New(rand.NewSource(42))
	for i := 0; i < 1000; i++ {
		price := 1 + rng.Int63n(2000)
		cents := rng.Int63n(20000000)
		var n int64
		for gross := price * 10000; gross+max(int64(500), gross*3/10000) <= cents; gross += price * 10000 {
			n += 100
		}
		if PlanBuy(float64(cents)/100, float64(price), 0, .0003, 5) != n {
			t.Fatalf("%d cents price %d want %d", cents, price, n)
		}
	}
	for _, v := range []struct {
		money float64
		qty   int64
		left  string
	}{{10000, 900, "995"}, {1005, 100, "0"}, {1004.99, 0, "1004.99"}} {
		a, _ := NewCashBook(v.money, 1)
		o := intent(1, "A", 1000)
		_, e := a.Settle(time.Unix(1, 0), New(1, v.money), []*order.Order{o}, map[string]m.BarSnapshot{"A": {Open: 10}}, m.CostConfig{MinCommission: 5}, nil)
		if e != nil || o.FilledQty != v.qty || o.Settlement.CashAfter != v.left {
			t.Fatal(e, o)
		}
	}
}
func TestOpeningSequence(t *testing.T) {
	for _, frozen := range []int64{0, 50, 150} {
		p := New(1, 1)
		p.Positions["Z"] = &Position{Quantity: 150}
		a, _ := NewCashBook(1, 1)
		a.ReservedCash = 1
		a.ReservedShares = map[string]int64{"Z": frozen}
		b, c, s := intent(1, "B", 100), intent(2, "C", 100), intent(3, "Z", 150)
		s.Side = vo.OrderSideSell
		os := []*order.Order{c, b, s}
		bars := map[string]m.BarSnapshot{"B": {Open: 10}, "C": {Open: 10}, "Z": {Open: 6.74}}
		d := time.Unix(1, 0)
		_, e := a.Settle(d, p, os, bars, m.CostConfig{MinCommission: 5}, nil)
		if e != nil || s.FilledQty != 150-frozen || c.FilledQty != 0 || (b.FilledQty == 100) != (frozen == 0) {
			t.Fatal(e, s, b, c)
		}
		if _, e = a.Settle(d, p, os, bars, m.CostConfig{}, nil); e == nil {
			t.Fatal("double apply")
		}
	}
}
func TestOpeningRollback(t *testing.T) {
	a, _ := NewCashBook(10000, 1)
	o := intent(1, "A", 100)
	for _, second := range []*order.Order{o, intent(2, "B", 100)} {
		_, e := a.Settle(time.Unix(1, 0), New(1, 10000), []*order.Order{o, second}, map[string]m.BarSnapshot{"A": {Open: 10}}, m.CostConfig{}, nil)
		if e == nil || o.Settlement != nil || a.Cash() != 10000 {
			t.Fatal(e, o)
		}
	}
}

func TestImpossibleQuote(t *testing.T) {
	o := intent(1, "X", 100)
	a, _ := NewCashBook(10000, 1)
	if _, err := a.Settle(time.Unix(1, 0), New(1, 10000), []*order.Order{o}, map[string]m.BarSnapshot{"X": {Open: 10}}, m.CostConfig{SlippageRate: 1}, nil); err == nil {
		t.Fatal("accepted slippage that makes the sell price zero")
	}
}
func TestReservedSlot(t *testing.T) {
	a, _ := NewCashBook(10000, 1)
	a.ReservedSlots = map[string]bool{"X": true}
	o, x, x2 := intent(1, "A", 100), intent(2, "X", 100), intent(3, "X", 100)
	bars := map[string]m.BarSnapshot{"A": {Open: 10}, "X": {Open: 10}}
	fills, e := a.Settle(time.Unix(1, 0), New(1, 10000), []*order.Order{o, x, x2}, bars, m.CostConfig{}, nil)
	if e != nil || len(fills) != 2 || o.Reason != "position_limit" || x2.Settlement.SlotsAfter != 1 || x2.Settlement.SharesAfter != 200 || x2.Settlement.SellableAfter != 0 {
		t.Fatal(e, o, x, x2)
	}
}
