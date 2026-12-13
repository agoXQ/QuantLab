package indicators

import (
	"math"
	"testing"

	domainInd "github.com/agoXQ/QuantLab/app/formula/domain/indicators"
	"github.com/agoXQ/QuantLab/app/formula/domain/series"
)

func TestTDXWindowFirstValidAndMostRecentTie(t *testing.T) {
	source := domainInd.SeriesArg(series.FromValues([]float64{math.NaN(), 2, 5, 5, 3}))
	source.HistoryStart = func(int) bool { return true }
	window := domainInd.NumberArg(0)
	for _, tc := range []struct {
		name string
		want []float64
	}{
		{"TDX_SUM", []float64{math.NaN(), 2, 7, 12, 15}},
		{"MULAR", []float64{math.NaN(), 2, 10, 50, 150}},
		{"TDX_HHVBARS", []float64{math.NaN(), 0, 0, 0, 1}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fn, found := NewLibrary().Get(tc.name)
			if !found {
				t.Fatal("function missing from indicator registry")
			}
			s, err := fn([]domainInd.Arg{source, window})
			if err != nil {
				t.Fatal(err)
			}
			for i, want := range tc.want {
				got := s.At(i)
				if got != want && !(math.IsNaN(got) && math.IsNaN(want)) {
					t.Errorf("sample %d: got %v, want %v", i, got, want)
				}
			}
		})
	}
}
