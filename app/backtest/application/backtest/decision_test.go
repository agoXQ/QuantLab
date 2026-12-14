package backtest

import (
	"fmt"
	"testing"

	"github.com/agoXQ/QuantLab/app/backtest/domain/decision"
	"github.com/agoXQ/QuantLab/app/backtest/domain/executor"
	"github.com/agoXQ/QuantLab/app/backtest/domain/order"
	"github.com/agoXQ/QuantLab/app/backtest/domain/trade"
	vo "github.com/agoXQ/QuantLab/app/backtest/domain/valueobject"
)

func TestDecisionMatch(t *testing.T) {
	r := decisionRun{book: decision.Book{"A": {Limit: 2000}, "B": {Limit: 2000}}, caps: map[string]float64{"A": 1200, "B": 1000}}
	a := &trade.Trade{OrderID: 1, StockCode: "A", Side: vo.OrderSideBuy, Quantity: 100, Price: 10, Commission: 5}
	b := &trade.Trade{OrderID: 2, StockCode: "B", Side: vo.OrderSideBuy, Quantity: 100, Price: 12}
	orders := []*order.Order{{ID: 1, StockCode: "A", Side: vo.OrderSideBuy, Quantity: 200}, {ID: 2, StockCode: "B", Side: vo.OrderSideBuy, Quantity: 100}}
	fills, rejects, err := r.settle(orders, []*trade.Trade{a, a, b}, 4000)
	if err != nil || len(fills) != 1 || len(rejects) != 1 || len(r.book) != 1 || r.book["A"].Cost != 1005 {
		t.Fatal(err, r.book)
	}
}

func BenchmarkDecisionSelection(b *testing.B) {
	for _, v1 := range []bool{false, true} {
		name := "legacy"
		if v1 {
			name = "v1"
		}
		b.Run(name, func(b *testing.B) {
			universe := make([]executor.Signal, 5000)
			for i := range universe {
				universe[i] = executor.Signal{StockCode: fmt.Sprint(i), Action: executor.SignalBuy, Score: float64(i)}
			}
			calls := 0
			for n := 0; n < b.N; n++ {
				for day := 0; day < 50; day++ {
					slots := 0
					if day == 0 {
						slots = 5
					}
					if !v1 || decision.Select(decision.Risk{}, "", slots, 1000) {
						limit := 5
						if v1 {
							limit = 0
						}
						rankedBuySignals(universe, limit)
						calls++
					}
				}
			}
			b.ReportMetric(float64(calls)/float64(b.N), "rank_calls/run")
		})
	}
}

func TestPlanFills(t *testing.T) {
	r := decisionRun{staged: true, book: decision.Book{"A": {Limit: 5000, Shares: 400, Cost: 4000, Stage: 1}}, caps: map[string]float64{"A": 1000}}
	fill := func(reason string, side vo.OrderSide, n int64) {
		o := &order.Order{ID: 1, StockCode: "A", Side: side, Quantity: 200, Reason: reason}
		f := &trade.Trade{OrderID: 1, StockCode: "A", Side: side, Price: 10, Quantity: n}
		if _, _, err := r.settle([]*order.Order{o}, []*trade.Trade{f, f}, 5000); err != nil {
			t.Fatal(err)
		}
	}
	fill("add:1", vo.OrderSideBuy, 200)
	fill("trim:1", vo.OrderSideSell, 100)
	fill("rebalance", vo.OrderSideBuy, 100)
	if b := r.book["A"]; b.Shares != 400 || b.Stage != 1 || b.TrimStage != 1 {
		t.Fatal(b)
	}
	fill("add:1", vo.OrderSideBuy, 100)
	if b := r.book["A"]; b.Stage != 2 || b.TrimStage != 1 {
		t.Fatal(b)
	}
}
