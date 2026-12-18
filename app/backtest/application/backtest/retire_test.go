package backtest

import (
	m "github.com/agoXQ/QuantLab/app/backtest/domain/marketdata"
	"github.com/agoXQ/QuantLab/app/backtest/domain/portfolio"
	"github.com/agoXQ/QuantLab/pkg/replaydata"
	"testing"
	"time"
)

func TestRetireZero(t *testing.T) {
	p := &portfolio.Portfolio{Cash: 10, Positions: map[string]*portfolio.Position{"600000": {Quantity: 100}}}
	dates := map[string]string{"600000": "2021-10-01"}
	if len(retire(p, dates, "2021-09-30")) != 0 || len(retire(p, dates, "2021-10-08")) != 1 || len(p.Positions) > 0 || p.Cash != 10 || len(retire(p, dates, "2021-10-09")) != 0 {
		t.Fatal("retirement did not settle once")
	}
}

func TestRetirementMerge(t *testing.T) {
	start := time.Date(2021, 1, 4, 0, 0, 0, 0, time.UTC)
	end := start.AddDate(0, 0, 1)
	x := replaydata.RetiredMember{Bars: map[string]replaydata.RetiredQuote{
		"2021-01-04": {Close: 2, Status: "trade"},
		"2021-01-05": {Close: 3, Status: "dual"},
		"2021-01-06": {Close: 4, Status: "trade"},
	}}
	b := completeRetired([]m.Bar{{TradeDate: start, Close: 1}}, x, "600000", start, end, nil)
	if len(b) != 2 || b[0].Close != 1 || b[1].Close != 3 || !b[1].Halted {
		t.Fatal(b)
	}
}

func TestRetiredBook(t *testing.T) {
	r := &decisionRun{retiring: map[string]bool{"600000": true}, caps: map[string]float64{"600000": 1}, rotation: []string{"600000", "600001"}}
	r.removeRetired("600000")
	if len(r.rotation) != 1 || len(r.caps) != 0 || len(r.retiring) != 0 {
		t.Fatal("retired risk reservations remain")
	}
}
