package breadth

import (
	"strconv"
	"testing"
)

func TestWindow(t *testing.T) {
	var w Window
	for i := 0; i < 19; i++ {
		w.Add("20", "1", false)
	}
	if w.Add("", "", true)[0].Reason != "halt" {
		t.Fatal("halt counted")
	}
	f := w.Add("10", "2", false)
	if f[1].High || f[1].Above || f[1].Low || f[1].Reason != "" || f[2].Reason != "short" {
		t.Fatal(f)
	}
	if !w.Add("11", "2", false)[1].High || !w.Add("7", "2", false)[1].Low {
		t.Fatal("strict extremes")
	}
	if w.Add("7", "", false)[0].Reason != "factor" || w.Add("", "", false)[0].Reason != "gap" {
		t.Fatal("missing")
	}
	if Delta(360, 600, 275, 500) != 5 || Delta(1, 16, 0, 1) != 6.3 {
		t.Fatal("delta")
	}
}
func TestOracle(t *testing.T) {
	var w Window
	var p []int
	for i := 0; i < 550; i++ {
		x := 10 + i*17%89
		p = append(p, x)
		fs := w.Add(strconv.Itoa(x), "1", false)
		for j, n := range Periods {
			if len(p) < n {
				continue
			}
			max, min, sum := 0, 100, x
			for _, v := range p[len(p)-n : i] {
				if v > max {
					max = v
				}
				if v < min {
					min = v
				}
				sum += v
			}
			f := fs[j]
			if f.Reason != "" || f.Above != (x*n > sum) || n > 5 && (f.High != (x > max) || f.Low != (x < min)) {
				t.Fatal(i, n, f)
			}
		}
	}
}
