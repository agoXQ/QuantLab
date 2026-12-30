package strategy

import (
	m "github.com/agoXQ/QuantLab/app/backtest/domain/marketdata"
	e "github.com/agoXQ/QuantLab/app/formula/domain/evaluator"
	"strconv"
	"testing"
	"time"
)

func TestReplayBatch(t *testing.T) {
	day := time.Date(2024, 1, 5, 0, 0, 0, 0, time.UTC)
	p := replayDataPort{bars: map[string][]m.Bar{}}
	q := e.BarsRequest{AsOfDate: day, LookbackBars: 2, StockCodes: []string{"absent"}}
	for i := range 256 {
		code := strconv.Itoa(i)
		q.StockCodes = append(q.StockCodes, code)
		for n := -3; n <= 1; n++ {
			p.bars[code] = append(p.bars[code], m.Bar{TradeDate: day.AddDate(0, 0, n), Close: float64(i + n)})
		}
	}
	data := p.loadReplayBars(t.Context(), q)
	if data["absent"] != nil || len(data["0"]) != 3 || cap(data["0"]) != 3 || data["0"][0].Close != -2 || data["1"][2].Close != 1 {
		t.Fatal("incorrect window")
	}
	data["0"] = append(data["0"], data["0"][2])
	data["1"][0].Close = 99
	if data["2"][0].Close != 0 || p.loadReplayBars(t.Context(), q)["1"][0].Close != -1 {
		t.Fatal("aliased series")
	}
	if n := testing.AllocsPerRun(5, func() { p.loadReplayBars(t.Context(), q) }); n > 32 {
		t.Fatalf("allocations for 256 symbols = %.0f, want <=32", n)
	}
}

func TestFastCloseRequiresSession(t *testing.T) {
	day := time.Date(2024, 1, 5, 0, 0, 0, 0, time.UTC)
	p := replayDataPort{requireSessionBar: true, bars: map[string][]m.Bar{"A": {{TradeDate: day.AddDate(0, 0, -1), Close: 12}}}}
	req := e.BarsRequest{AsOfDate: day, StockCodes: []string{"A"}}
	if p.DailyClose(req, "A").Len() != 0 {
		t.Fatal("missing decision day used previous close")
	}
	p.requireSessionBar = false
	if p.DailyClose(req, "A").Len() != 1 {
		t.Fatal("lost legacy as-of close")
	}
}
