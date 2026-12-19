package portfolio

import (
	"testing"
	"time"
)

func TestSnapshotStableAcrossMapIterations(t *testing.T) {
	p := New(1, 0)
	// A different order of floating-point additions changes the last bit.
	for code, value := range map[string]float64{"000003": 4100.13, "000001": 2100.11, "000002": 1700.23} {
		p.Positions[code] = &Position{StockCode: code, MarketValue: value}
	}
	var want float64
	for _, v := range []float64{2100.11, 1700.23, 4100.13} {
		want += v
	}
	for i := 0; i < 128; i++ {
		s := p.Snapshot(time.Time{})
		if s.TotalAsset != want || s.MarketValue != want {
			t.Fatalf("iteration %d: %.17g want %.17g", i, s.TotalAsset, want)
		}
		for j, c := range []string{"000001", "000002", "000003"} {
			if s.Positions[j].StockCode != c {
				t.Fatalf("iteration %d: unstable position order at %d: %s", i, j, s.Positions[j].StockCode)
			}
		}
	}
}
