package backtest

import (
	m "github.com/agoXQ/QuantLab/app/backtest/domain/marketdata"
	"github.com/agoXQ/QuantLab/app/backtest/domain/matching"
	o "github.com/agoXQ/QuantLab/app/backtest/domain/order"
	"github.com/agoXQ/QuantLab/app/backtest/domain/portfolio"
	"github.com/agoXQ/QuantLab/app/backtest/domain/valueobject"
	eng "github.com/agoXQ/QuantLab/app/backtest/infrastructure/matching"
	"github.com/agoXQ/QuantLab/pkg/replaydata"
	"testing"
	"time"
)

func TestFrozenHalt(t *testing.T) {
	d := normalizeDate(time.Date(2025, 1, 3, 0, 0, 0, 0, time.UTC))
	b := map[string][]m.Bar{"000070": {{StockCode: "000070", TradeDate: d.AddDate(0, 0, -1), Close: 8}}}
	p := &replaydata.Sessions{Halts: map[string]map[string]replaydata.Halt{"000070": {"2025-01-03": {Close: 8, ID: 1}}}}
	if err := applySessions(b, p, []string{"000070"}, d, d); err != nil {
		t.Fatal(err)
	}
	s := buildBarSnapshot(indexBars(b), b, d, []*o.Order{{StockCode: "000070"}})["000070"]
	if !s.Halted || s.Close != 8 {
		t.Errorf("expected halted valuation, got %+v", s)
	}

	orders := []*o.Order{{StockCode: "000070", Side: valueobject.OrderSideBuy}, {StockCode: "000070", Side: valueobject.OrderSideSell}}
	trades, rejects := eng.NewNextOpenEngine(eng.EngineConfig{}).Match(orders, buildBarSnapshot(indexBars(b), b, d, orders), matching.CostConfig{})
	if len(trades) != 0 || len(rejects) != 2 || rejects[0].Reason != "halted" || rejects[1].Reason != "halted" {
		t.Fatal(trades, rejects)
	}
	port := portfolio.New(1, 500)
	port.Positions["000070"] = &portfolio.Position{StockCode: "000070", Quantity: 100, CostPrice: 7}
	prices := map[string]float64{}
	closesAt(indexBars(b), b, d, prices)
	port.MarkToMarket(prices)
	if port.Snapshot(d).TotalAsset != 1300 {
		t.Fatal(port.Snapshot(d))
	}
}

func TestHistoryWindows(t *testing.T) {
	d := time.Date(2020, 1, 3, 0, 0, 0, 0, time.UTC)
	bars := map[string][]m.Bar{"600000": {{TradeDate: d.AddDate(0, 0, -1)}, {TradeDate: d, Close: 10}, {TradeDate: d.AddDate(0, 0, 1)}}}
	s := &replaydata.Sessions{History: &replaydata.History{SHA: "v1"}, Listing: map[string]string{"600000": "2020-01-03"}, Delisting: map[string]string{"600000": "2020-01-04"}}
	if err := applySessions(bars, s, []string{"600000"}, d, d); err != nil || len(bars["600000"]) != 1 || !bars["600000"][0].Halted {
		t.Fatal("history restriction missing")
	}
}
