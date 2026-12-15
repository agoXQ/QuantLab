package analysis

import (
	"github.com/agoXQ/QuantLab/app/backtest/domain/report"
	"testing"
	"time"
)

func TestWindow(t *testing.T) {
	var curve []report.EquityPoint
	var days []string
	for i, v := range []float64{200, 100, 80, 100, 80, 90} {
		d := time.Date(2024, 1, i+1, 0, 0, 0, 0, time.UTC)
		days = append(days, d.Format(time.DateOnly))
		curve = append(curve, report.EquityPoint{TradeDate: d, TotalAsset: v})
	}
	w := Window(curve, days[1:], days[1], days[5])
	if w.Loss != "0.200000" || w.Peak != days[1] || w.Trough != days[2] || w.Recovery != days[3] {
		t.Fatal(w)
	}
	if w = Window(curve, days[3:], days[3], days[5]); w.State != "unrecovered" || w.Recovery != "" {
		t.Fatal(w)
	}
	if w = Window(curve[:5], days, days[0], days[5]); w.State != "unavailable" || w.Loss != "" {
		t.Fatal(w)
	}
	if w = Window(curve, days, days[0], days[5]); w.Loss != "0.600000" {
		t.Fatal(w)
	}
}
func TestConstraint(t *testing.T) {
	c := Constraint{Metric: "annual_return", Direction: "higher", MinDelta: "-2"}
	d, ok := Evaluate(c, 0.18, 0.15)
	if !ok || d.Value != "-3.000000" || d.Unit != "percentage_point" || d.Verdict != "unmet" {
		t.Fatal(d)
	}
	if d, ok = Evaluate(c, 0.18, 0.16); !ok || d.Verdict != "met" {
		t.Fatal(d)
	}
}
