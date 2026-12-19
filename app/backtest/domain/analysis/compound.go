package analysis

import (
	"github.com/agoXQ/QuantLab/app/backtest/domain/report"
	"math"
	"time"
)

// Compound uses calendar anniversaries and an inclusive end day.
func Compound(start, end time.Time, initial float64, r *report.PerformanceReport) (*float64, float64, string) {
	if r == nil || len(r.EquityCurve) == 0 {
		return nil, 0, "MISSING_EQUITY"
	}
	principal := r.FinalAsset
	last := r.EquityCurve[len(r.EquityCurve)-1].TotalAsset
	if math.IsNaN(last) || math.IsInf(last, 0) || math.Abs(last-principal) > .01 {
		return nil, 0, "INCONSISTENT_FINAL_ASSET"
	}
	if start.IsZero() || end.IsZero() || end.Before(start) || initial <= 0 || principal < 0 || math.IsNaN(initial+principal) || math.IsInf(initial+principal, 0) {
		return nil, 0, "INVALID_PERIOD_OR_ASSETS"
	}
	day := func(t time.Time) time.Time { y, m, d := t.Date(); return time.Date(y, m, d, 0, 0, 0, 0, time.UTC) }
	start = day(start)
	until := day(end).AddDate(0, 0, 1)
	anniversary := func(n int) time.Time {
		a := start.AddDate(n, 0, 0)
		if a.Month() != start.Month() {
			return a.AddDate(0, 0, -1)
		}
		return a
	}
	n := until.Year() - start.Year()
	if anniversary(n).After(until) {
		n--
	}
	left := anniversary(n)
	years := float64(n) + until.Sub(left).Hours()/anniversary(n+1).Sub(left).Hours()
	v := -1.0
	if principal > 0 {
		v = math.Expm1((math.Log(principal) - math.Log(initial)) / years)
	}
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return nil, years, "OVERFLOW"
	}
	return &v, years, ""
}
