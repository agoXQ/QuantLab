package backtest

import (
	"math"
	"testing"
	"time"

	md "github.com/agoXQ/QuantLab/app/backtest/domain/marketdata"
	"github.com/agoXQ/QuantLab/app/backtest/domain/order"
	"github.com/agoXQ/QuantLab/pkg/replaymetrics"
)

func TestReplayWindowIndex(t *testing.T) {
	day := time.Date(2024, 3, 1, 0, 0, 0, 0, time.UTC)
	prior := md.Bar{TradeDate: day.AddDate(0, 0, -1), Open: 3, Close: 4}
	suspended := "S"
	for _, trim := range []bool{true, false} {
		history := map[string][]md.Bar{"A": {prior, prior}, "B": {prior}, suspended: {prior}}
		bars := map[string][]md.Bar{
			"A": {{TradeDate: day, Open: 5, Close: 6}, {TradeDate: day.Add(time.Hour), Open: 9, Close: 10}},
			"B": {{TradeDate: day, Open: 19, Close: 20}},
		}
		ctx, c := replaymetrics.Observe(t.Context())
		idx, ok := indexReplayWindow(ctx, bars, history, trim)
		if !ok || len(history) != 0 || len(bars["A"]) != 4 || len(bars[suspended]) != 1 || idx["A"][day] != 3 || idx["B"][day] != 1 {
			t.Fatalf("bad offsets or missing history, trim=%t: %v", trim, idx)
		}
		work := c.Snapshot()
		want := int64(7)
		if trim {
			want = 3
		}
		if work["index_rows"] != want || work["history_rows"] != 4 || (trim && len(idx[suspended]) > 0) {
			t.Fatalf("bad history accounting: %v", work)
		}
		closes := make(map[string]float64)
		closesAt(idx, bars, day, closes)
		if closes["A"] != 10 || closes["B"] != 20 || !math.IsNaN(closes[suspended]) {
			t.Fatalf("wrong close: %v", closes)
		}
		open := buildBarSnapshot(idx, bars, day, []*order.Order{{StockCode: "A"}, {StockCode: "B"}, {StockCode: suspended}})
		if len(open) != 2 || open["A"].Open != 9 || open["B"].Open != 19 {
			t.Fatalf("wrong open: %v", open)
		}
	}
}

func TestReplayWindowHistoryLength(t *testing.T) {
	bars := map[string][]md.Bar{"A": make([]md.Bar, 121)}
	for _, n := range []int{-1, 0, 59, 60, 61} {
		want := n + 1
		if n <= 0 {
			want = 121
		}
		if got := len(retainReplayHistory(bars, n)["A"]); got != want {
			t.Errorf("lookback %d kept %d bars, want %d", n, got, want)
		}
	}
}
