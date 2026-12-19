package server

import (
	j "github.com/agoXQ/QuantLab/app/backtest/domain/backtestjob"
	"github.com/agoXQ/QuantLab/app/backtest/domain/report"
	"testing"
	"time"
)

func TestCAGR(t *testing.T) {
	for _, x := range []struct {
		start, end string
		final      float64
		want       any
	}{
		{"2021-01-01", "2025-12-31", 132805, "0.058383"},
		{"2021-01-01", "2025-12-31", 1925.8, "-0.546140"},
		{"2020-02-29", "2021-02-27", 110000, "0.100000"},
		{"2020-02-29", "2021-02-27", 0, "-1.000000"},
		{"2020-02-29", "2021-02-27", -1, nil},
		{"2025-02-01", "2025-01-01", 101, nil},
	} {
		a := &j.BacktestJob{InitialCapital: 100000}
		a.Range.Start, _ = time.Parse(time.DateOnly, x.start)
		a.Range.End, _ = time.Parse(time.DateOnly, x.end)
		e := &evidence{j: a, report: &report.PerformanceReport{FinalAsset: x.final, EquityCurve: []report.EquityPoint{{TotalAsset: x.final}}}}
		v, ok := e.summary()["metrics"].(fields)["cagr"].(fields)
		if !ok || v["value"] != x.want {
			t.Errorf("final %v: got %#v want %v", x.final, v, x.want)
		}
	}
}
