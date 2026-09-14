package indicators

import (
	domainInd "github.com/agoXQ/QuantLab/app/formula/domain/indicators"
	"github.com/agoXQ/QuantLab/app/formula/domain/series"
	"math"
)

// Frozen pre-optimization implementations for exact differential tests.
func referenceRollingExtreme(s series.Series, n int, max bool) series.Series {
	out := make([]float64, s.Len())
	for i := 0; i < s.Len(); i++ {
		if i+1 < n {
			out[i] = math.NaN()
			continue
		}
		ext := math.NaN()
		for j := i - n + 1; j <= i; j++ {
			v := s.At(j)
			if math.IsNaN(v) {
				ext = math.NaN()
				break
			}
			if math.IsNaN(ext) {
				ext = v
				continue
			}
			if max && v > ext {
				ext = v
			}
			if !max && v < ext {
				ext = v
			}
		}
		out[i] = ext
	}
	r, _ := series.NewSeries(s.Timestamps(), out)
	return r
}

func referenceRollingExtremeBars(s series.Series, n int, max bool) series.Series {
	out := make([]float64, s.Len())
	for i := 0; i < s.Len(); i++ {
		if i+1 < n {
			out[i] = math.NaN()
			continue
		}
		extIdx := -1
		ext := math.NaN()
		for j := i - n + 1; j <= i; j++ {
			v := s.At(j)
			if math.IsNaN(v) {
				extIdx = -1
				break
			}
			if extIdx == -1 {
				ext = v
				extIdx = j
				continue
			}
			// TDX-style tie handling: the most recent extreme wins, so
			// HHVBARS/LLVBARS can return 0 on repeated highs/lows.
			if max && v >= ext {
				ext = v
				extIdx = j
			}
			if !max && v <= ext {
				ext = v
				extIdx = j
			}
		}
		if extIdx == -1 {
			out[i] = math.NaN()
			continue
		}
		out[i] = float64(i - extIdx)
	}
	r, _ := series.NewSeries(s.Timestamps(), out)
	return r
}

func referenceCount(args []domainInd.Arg) (series.Series, error) {
	if err := requireArgs("COUNT", len(args), 2); err != nil {
		return series.Series{}, err
	}
	anchor, _ := firstSeries(args)
	cond, err := asSeries("COUNT", 0, args[0], anchor)
	if err != nil {
		return series.Series{}, err
	}
	n, err := asInt("COUNT", 1, args[1])
	if err != nil {
		return series.Series{}, err
	}

	out := make([]float64, cond.Len())
	for i := 0; i < cond.Len(); i++ {
		if i+1 < n {
			out[i] = math.NaN()
			continue
		}
		c := 0
		missing := false
		for j := i - n + 1; j <= i; j++ {
			v := cond.At(j)
			if math.IsNaN(v) || math.IsInf(v, 0) {
				missing = true
			} else if v != 0 {
				c++
			}
		}
		if missing {
			out[i] = math.NaN()
		} else {
			out[i] = float64(c)
		}
	}
	return series.NewSeries(cond.Timestamps(), out)
}
