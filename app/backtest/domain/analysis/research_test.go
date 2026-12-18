package analysis

import (
	"github.com/agoXQ/QuantLab/app/backtest/domain/report"
	"testing"
	"time"
)

func TestResearchFees(t *testing.T) {
	x := []Fill{{0, "X", "BUY", 10, 10, 2, 0, 1}, {1, "X", "SELL", 10, 11, 2, 1, 1}}
	r := Attribute(x, []Day{{MV: map[string]float64{"X": 100}}, {MV: map[string]float64{}}}, 5)
	if r["pre_cost_pnl"] != 12.0 || r["closed_cycles"] != 1 || r["net_pnl"] != 5.0 {
		t.Fatal(r)
	}
	if Attribute(x, []Day{{}, {}}, 70) != nil {
		t.Fatal("accepted mismatch")
	}
}
func TestResearchSplit(t *testing.T) {
	var p []report.EquityPoint
	for y := 2020; y <= 2025; y++ {
		p = append(p, report.EquityPoint{TradeDate: time.Date(y, 12, 31, 0, 0, 0, 0, time.UTC), TotalAsset: float64(100 - (y-2020)*10)})
	}
	v := Periods(p, 100)
	if len(v) != 3 || v[2].StartAsset != 60 || v[2].EndAsset != 50 {
		t.Fatal(v)
	}
}
func TestFirstAndSplit(t *testing.T) {
	a := FirstClose([]Fill{{0, "X", "BUY", 10, 10, 1, 0, 0}}, []Day{{Marks: map[string]float64{"X": 10}}})
	if a["positive_rate"] != 0.0 {
		t.Fatal(a)
	}
	p := []report.EquityPoint{{TradeDate: time.Date(2024, 12, 31, 0, 0, 0, 0, time.UTC), TotalAsset: 80}, {TradeDate: time.Date(2025, 1, 2, 0, 0, 0, 0, time.UTC), TotalAsset: 60}}
	x := Split(p, 100, "2025-01-01", "2025-01-31")
	if x["holdout"].(Period).Return != -0.25 || Split(p, 100, "2026-01-01", "2026-12-31") != nil {
		t.Fatal(x)
	}
}

func TestPartialAndOpen(t *testing.T) {
	f := []Fill{{0, "X", "BUY", 10, 10, 5, 0, 1}, {1, "X", "SELL", 3, 12, 5, 1, 1}, {2, "X", "SELL", 7, 12, 5, 1, 1}, {2, "Y", "BUY", 1, 8, 5, 0, 0}}
	d := []Day{{MV: map[string]float64{"X": 100}}, {MV: map[string]float64{"X": 84}}, {MV: map[string]float64{"Y": 12}}}
	x := Attribute(f, d, 2)
	if x["closed_cycles"] != 1 || x["open_positions"] != 1 || x["mean_holding_sessions"] != 2.0 || x["commission_equal_5_count"] != 4 {
		t.Fatal(x)
	}
}
