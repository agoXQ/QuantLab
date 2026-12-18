package backtest

import (
	m "github.com/agoXQ/QuantLab/app/backtest/domain/marketdata"
	"github.com/agoXQ/QuantLab/app/backtest/domain/matching"
	o "github.com/agoXQ/QuantLab/app/backtest/domain/order"
	"github.com/agoXQ/QuantLab/app/backtest/domain/valueobject"
	eng "github.com/agoXQ/QuantLab/app/backtest/infrastructure/matching"
	"github.com/agoXQ/QuantLab/pkg/replaydata"
	"testing"
	"time"
)

func TestOpeningRestrictions(t *testing.T) {
	d := time.Date(2025, 1, 2, 0, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		open, close float64
		hit         int
		reason      string
	}{{12, 10, 1, "limit_up"}, {8, 10, -1, "limit_down"}, {10, 12, 0, ""}, {10, 8, 0, ""}} {
		b := map[string][]m.Bar{"000001": {{StockCode: "000001", TradeDate: d, Open: tc.open, High: 12, Low: 8, Close: tc.close}}}
		p := &replaydata.Sessions{Opening: &replaydata.Opening{Hits: map[string]map[string]int{"000001": {"2025-01-02": tc.hit}}}}
		if e := applySessions(b, p, []string{"000001"}, d, d); e != nil {
			t.Fatal(e)
		}
		orders := []*o.Order{{StockCode: "000001", Side: valueobject.OrderSideBuy, Quantity: 100}, {StockCode: "000001", Side: valueobject.OrderSideSell, Quantity: 100}}
		s := buildBarSnapshot(indexBars(b), b, d, orders)
		fills, rejected := eng.NewNextOpenEngine(eng.EngineConfig{}).Match(orders, s, matching.CostConfig{})
		if tc.hit == 0 {
			if len(fills) != 2 {
				t.Error("intraday affected opening")
			}
			continue
		}
		i := 0
		if tc.hit < 0 {
			i = 1
		}
		if len(rejected) != 1 || len(fills) != 1 || rejected[0] != orders[i] || orders[i].Reason != tc.reason {
			t.Errorf("incorrect side or reason %v %d %d %s", tc, len(fills), len(rejected), orders[i].Reason)
		}
	}
}
