package indicators

import (
	"fmt"
	"math"
	"math/rand"
	"testing"

	domainInd "github.com/agoXQ/QuantLab/app/formula/domain/indicators"
	"github.com/agoXQ/QuantLab/app/formula/domain/series"
)

var rollingSink series.Series

func TestRollingAllocationBudget(t *testing.T) {
	s := series.FromValues(make([]float64, 250))
	allocs := testing.AllocsPerRun(100, func() { rollingSink = rollingMean(s, 20) })
	if allocs > 3 {
		t.Fatalf("one rolling indicator allocated %.0f objects; budget 3 (avoid duplicate time axes)", allocs)
	}
}

func TestRollingMatchesReference(t *testing.T) {
	rng := rand.New(rand.NewSource(42))
	for _, size := range []int{0, 1, 2, 20, 250} {
		values := make([]float64, size)
		for i := range values {
			values[i] = float64(rng.Intn(9) - 4)
		}
		for _, special := range []float64{0, math.Copysign(0, -1), math.NaN(), math.Inf(1), math.Inf(-1)} {
			if size > 1 {
				values[size/2] = special
			}
			s := series.FromValues(values)
			for _, n := range []int{1, 2, 5, 20, 120, 300} {
				for _, max := range []bool{false, true} {
					assertRollingEqual(t, rollingExtreme(s, n, max), referenceRollingExtreme(s, n, max))
					assertRollingEqual(t, rollingExtremeBars(s, n, max), referenceRollingExtremeBars(s, n, max))
				}
				args := []domainInd.Arg{domainInd.SeriesArg(s), domainInd.NumberArg(float64(n))}
				got, err := count(args)
				if err != nil {
					t.Fatal(err)
				}
				want, err := referenceCount(args)
				if err != nil {
					t.Fatal(err)
				}
				assertRollingEqual(t, got, want)
			}
		}
	}
}

func assertRollingEqual(t *testing.T, got, want series.Series) {
	t.Helper()
	if !got.AlignedWith(want) {
		t.Fatal("time axis changed")
	}
	for i := 0; i < got.Len(); i++ {
		if math.IsNaN(got.At(i)) && math.IsNaN(want.At(i)) {
			continue
		}
		if math.Float64bits(got.At(i)) != math.Float64bits(want.At(i)) {
			t.Fatalf("sample %d: got %v want %v", i, got.Values(), want.Values())
		}
	}
}

func TestRollingExtremaQueueEdges(t *testing.T) {
	for _, pattern := range []func(int) float64{
		func(i int) float64 { return float64(i) },
		func(i int) float64 { return -float64(i) },
		func(int) float64 { return 7 },
		func(int) float64 { return math.NaN() },
		func(i int) float64 { return []float64{0, math.Copysign(0, -1)}[i%2] },
		func(i int) float64 { return []float64{math.Inf(1), math.NaN(), math.Inf(-1), 3}[i%4] },
	} {
		values := make([]float64, 1000)
		for i := range values {
			values[i] = pattern(i)
		}
		s := series.FromValues(values)
		for _, n := range []int{1, 2, 20, 120, 1000, 1001, int(^uint(0) >> 1)} {
			for _, max := range []bool{false, true} {
				assertRollingEqual(t, rollingExtreme(s, n, max), referenceRollingExtreme(s, n, max))
				assertRollingEqual(t, rollingExtremeBars(s, n, max), referenceRollingExtremeBars(s, n, max))
			}
		}
	}
}

func BenchmarkRollingWindow(b *testing.B) {
	values := make([]float64, 1000)
	for i := range values {
		values[i] = float64((i * 17) % 101)
	}
	s := series.FromValues(values)
	for _, n := range []int{20, 120, 500} {
		b.Run(fmt.Sprint(n), func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				rollingSink = rollingExtreme(s, n, true)
			}
		})
	}
}
