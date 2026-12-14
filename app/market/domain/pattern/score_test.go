package pattern

import (
	"math"
	"testing"
)

func series(scale float64) []Bar {
	b := make([]Bar, 31)
	for i := range b {
		v := 10 + scale*[]float64{0, 1, 2, 1, 3, 5}[i%6]
		b[i] = Bar{Open: v, High: v, Low: v, Close: v, Volume: 10}
	}
	return b
}
func TestSimilarity(t *testing.T) {
	a, b := series(1), series(.1)
	f, err := Extract(a, 12, Default)
	if err != nil {
		t.Fatal(err)
	}
	s := Compare(f, f, Default)
	if s.Total != 100 {
		t.Fatal(s)
	}
	g, _ := Extract(b, 12, Default)
	s = Compare(f, g, Default)
	if *s.Scores["shape"] != 100 || *s.Scores["amplitude"] >= 100 {
		t.Fatal(s)
	}
	w := Weights{"shape": 1}
	if Compare(f, g, w).Total != 100 || Compare(f, g, w).Scores["ma"] != nil {
		t.Fatal("disabled")
	}
	for _, v := range []float64{0, -1, math.Inf(1), math.NaN()} {
		if (Weights{"shape": v}).Valid() {
			t.Fatal(v)
		}
	}
	if _, e := Extract(a[:12], 12, Default); e == nil {
		t.Fatal("warmup")
	}
	for _, n := range []int{9, 10, 60, 61} {
		_, e := Extract(append(a, a...), n, w)
		if (e == nil) != (n == 10 || n == 60) {
			t.Fatal(n)
		}
	}
}

func TestWeightsAndRounding(t *testing.T) {
	a := Features{"shape": {0}, "volume": {0}}
	b := Features{"shape": {.1}, "volume": {.4}}
	if Compare(a, b, Weights{"shape": 2, "volume": 1}).Total != 80 {
		t.Fatal("normalization")
	}
	if Compare(a, Features{"shape": {.1495}}, Weights{"shape": 1}).Total != 85.1 {
		t.Fatal("half up")
	}
	x := series(0)
	f, _ := Extract(x, 12, Default)
	x[30].Volume = 999
	g, _ := Extract(x, 12, Default)
	s := Compare(f, g, Default)
	if *s.Scores["shape"] != 100 || *s.Scores["volume"] >= 100 {
		t.Fatal("flat and volume")
	}
}

func TestAmplitudeReturn(t *testing.T) {
	bars := series(0)
	bars[30].High = 15
	bars[30].Close = 15
	features, err := Extract(bars, 12, Weights{"amplitude": 1})
	if err != nil || features["amplitude"][0] != .75 {
		t.Fatal(features, err)
	}
}
