package strategy

import (
	"testing"
	"time"

	market "github.com/agoXQ/QuantLab/app/backtest/domain/marketdata"
	domain "github.com/agoXQ/QuantLab/app/formula/domain/evaluator"
	"github.com/agoXQ/QuantLab/pkg/replaydata"
)

func TestPriceOnlyReplayAllocations(t *testing.T) {
	day := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
	bars := make([]market.Bar, 64)
	for i := range bars {
		bars[i].TradeDate = day.AddDate(0, 0, i)
		bars[i].Close = float64(i + 1)
	}
	req := domain.BarsRequest{StockCodes: []string{"000001"}, AsOfDate: bars[63].TradeDate, LookbackBars: 64}
	p := replayDataPort{bars: map[string][]market.Bar{"000001": bars}}
	cost := func() float64 {
		return testing.AllocsPerRun(40, func() {
			if p.loadReplayBars(t.Context(), req)["000001"][63].Close != 64 {
				t.Fatal("wrong close")
			}
		})
	}
	base := cost()
	p.snapshot = &replaydata.Snapshot{Daily: map[string]map[string]*replaydata.Observation{"000002": {}}}
	if n := cost(); n > base+1 {
		t.Errorf("empty symbol evidence allocated %.0f vs %.0f", n, base)
	}
	p.snapshot.Daily["000001"] = map[string]*replaydata.Observation{"2024-01-01": {Values: map[string]float64{"upper": 11}}}
	if b := p.loadReplayBars(t.Context(), req)["000001"][0]; !b.LimitKnown || b.UpperLimit != 11 {
		t.Fatal("lost dated evidence")
	}
}
