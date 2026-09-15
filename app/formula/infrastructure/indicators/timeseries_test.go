package indicators

import (
	"math"
	"testing"

	domainInd "github.com/agoXQ/QuantLab/app/formula/domain/indicators"
	"github.com/agoXQ/QuantLab/app/formula/domain/series"
)

func TestRefSupportsPerBarOffsets(t *testing.T) {
	values := series.FromValues([]float64{10, 20, 30, 40, 50})
	offsets := series.FromValues([]float64{math.NaN(), 1, 2, 0, 3})

	got, err := ref([]domainInd.Arg{domainInd.SeriesArg(values), domainInd.SeriesArg(offsets)})
	if err != nil {
		t.Fatalf("ref failed: %v", err)
	}
	want := []float64{math.NaN(), 10, 10, 40, 20}
	for i, expected := range want {
		actual := got.At(i)
		if math.IsNaN(expected) {
			if !math.IsNaN(actual) {
				t.Fatalf("bar %d: expected NaN, got %v", i, actual)
			}
			continue
		}
		if actual != expected {
			t.Fatalf("bar %d: expected %v, got %v", i, expected, actual)
		}
	}
}

func TestRefRejectsNegativePerBarOffset(t *testing.T) {
	values := series.FromValues([]float64{10, 20})
	offsets := series.FromValues([]float64{0, -1})

	_, err := ref([]domainInd.Arg{domainInd.SeriesArg(values), domainInd.SeriesArg(offsets)})
	if err == nil {
		t.Fatal("expected future offset to be rejected")
	}
}
