package analysis

import (
	"github.com/agoXQ/QuantLab/app/backtest/domain/report"
	"math"
	"testing"
	"time"
)

func TestMissingAssetEvidence(t *testing.T) {
	d := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
	for _, final := range []float64{0, math.Inf(1), math.NaN()} {
		v, _, reason := Compound(d, d, 100, &report.PerformanceReport{FinalAsset: final, EquityCurve: []report.EquityPoint{{TotalAsset: 100}}})
		if v != nil || reason == "" {
			t.Errorf("missing final asset shown as a total loss: %v %s", v, reason)
		}
	}
}
