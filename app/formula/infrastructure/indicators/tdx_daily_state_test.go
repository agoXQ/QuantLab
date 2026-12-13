package indicators

import (
	"math"
	"testing"

	domainInd "github.com/agoXQ/QuantLab/app/formula/domain/indicators"
	"github.com/agoXQ/QuantLab/app/formula/domain/series"
)

func TestTDXStateAfterMissingSamples(t *testing.T) {
	for _, tc := range []struct {
		name   string
		input  []float64
		number float64
		want   []float64
	}{
		{"TDX_EMA", []float64{10, 12, math.NaN(), 20, 22}, 3, []float64{10, 11, math.NaN(), 20, 21}},
		{"EXPMEMA", []float64{10, 12, math.NaN(), 20, 22}, 2, []float64{math.NaN(), 11, math.NaN(), math.NaN(), 21}},
		{"TDX_FILTER", []float64{math.NaN(), 1, 1, 1}, 0, []float64{math.NaN(), 1, 0, 0}},
		{"TDX_FILTER", []float64{1, math.NaN(), 1, 1}, 2, []float64{1, math.NaN(), 0, 1}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in := domainInd.SeriesArg(series.FromValues(tc.input))
			in.HistoryStart = func(int) bool { return true }
			fn, found := NewLibrary().Get(tc.name)
			if !found {
				t.Fatal("indicator missing")
			}
			got, err := fn([]domainInd.Arg{in, domainInd.NumberArg(tc.number)})
			if err != nil {
				t.Fatal(err)
			}
			for i, want := range tc.want {
				if x := got.At(i); x != want && !(math.IsNaN(x) && math.IsNaN(want)) {
					t.Errorf("bar %d got %v, want %v", i, x, want)
				}
			}
		})
	}
}
