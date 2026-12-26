package indicators

import (
	"math"
	"testing"

	"github.com/agoXQ/QuantLab/app/formula/domain/series"
)

// Exercise the borrowed path independently of the concrete Series fast path.
type borrowedCloses []float64

func (s borrowedCloses) Len() int         { return len(s) }
func (s borrowedCloses) At(i int) float64 { return s[i] }

func TestLastMAFloatingOrder(t *testing.T) {
	s := borrowedCloses{1e20, -1e20, 3, math.Nextafter(3, 4), math.Inf(1), math.Inf(-1), math.NaN()}
	for _, n := range []int{1, 2, 3, 7, 8} {
		full := rollingMean(series.FromValues(s), n)
		for i := range s {
			got := (&library{}).LastMA(s[:i+1], n)
			want := full.At(i)
			if math.Float64bits(got) != math.Float64bits(want) && !(math.IsNaN(got) && math.IsNaN(want)) {
				t.Fatalf("n=%d end=%d got %v, want %v", n, i+1, got, want)
			}
		}
	}
	if got := (&library{}).LastMA(s[:3], 3); got != 1 {
		t.Fatalf("changed addition order: %v", got)
	}
}

// Most formulas still request full histories. Keep this benchmark separate
// from the last-point V2 workload so regressions there remain visible.
func BenchmarkRollingMean(b *testing.B) {
	s := series.FromValues(make([]float64, 250))
	b.ReportAllocs()
	for b.Loop() {
		rollingSink = rollingMean(s, 60)
	}
}
