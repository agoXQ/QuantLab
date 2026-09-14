package backtest

import (
	"math"
	"testing"
	"time"

	domexec "github.com/agoXQ/QuantLab/app/backtest/domain/executor"
	dommarket "github.com/agoXQ/QuantLab/app/backtest/domain/marketdata"
)

func TestSignalsToExplainBoundsDiagnosticPayload(t *testing.T) {
	signals := make([]domexec.Signal, 250)
	for i := range signals {
		signals[i] = domexec.Signal{StockCode: "stock", Action: domexec.SignalBuy, Score: float64(i)}
	}

	logs := signalsToExplain(signals, "buy_rule", 20)
	if got := len(logs); got != 20 {
		t.Fatalf("expected 20 diagnostic signals, got %d", got)
	}
	if logs[0].Score != 0 || logs[len(logs)-1].Score != 19 {
		t.Fatalf("signal order changed while trimming: first=%v last=%v", logs[0].Score, logs[len(logs)-1].Score)
	}
}

func TestBarIndexReferencesSourceBarsWithoutCopyingValues(t *testing.T) {
	day := time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)
	bars := map[string][]dommarket.Bar{
		"000001.SZ": {{TradeDate: day, Open: 10, High: 12, Low: 9, Close: 11, Volume: 100}},
	}
	idx := indexBars(bars)

	// The index stores an offset, so changed source data is observed through
	// both replay lookup helpers instead of retaining a second Bar value.
	bars["000001.SZ"][0].Close = 13
	closes := make(map[string]float64)
	closesAt(idx, bars, day, closes)
	if got := closes["000001.SZ"]; got != 13 {
		t.Fatalf("close came from a copied bar: got %v", got)
	}
	if _, ok := closes["missing"]; ok {
		t.Fatal("unexpected stock in close map")
	}
	if math.IsNaN(closes["000001.SZ"]) {
		t.Fatal("expected current close")
	}
}
