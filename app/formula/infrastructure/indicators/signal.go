package indicators

import (
	"math"

	domainInd "github.com/agoXQ/QuantLab/app/formula/domain/indicators"
	"github.com/agoXQ/QuantLab/app/formula/domain/series"
)

// cross implements CROSS(a, b): 1 on the bar where a transitions from
// <= b to > b, 0 otherwise. NaN is preserved on bars where either input is
// NaN, including the very first bar where the previous value is unknown.
func cross(args []domainInd.Arg) (series.Series, error) {
	if err := requireArgs("CROSS", len(args), 2); err != nil {
		return series.Series{}, err
	}
	anchor, _ := firstSeries(args)
	a, err := asSeries("CROSS", 0, args[0], anchor)
	if err != nil {
		return series.Series{}, err
	}
	b, err := asSeries("CROSS", 1, args[1], anchor)
	if err != nil {
		return series.Series{}, err
	}
	if a.Len() != b.Len() {
		return series.Series{}, fmtAlignError("CROSS")
	}

	out := make([]float64, a.Len())
	for i := 0; i < a.Len(); i++ {
		if i == 0 {
			out[i] = math.NaN()
			continue
		}
		av, bv := a.At(i), b.At(i)
		ap, bp := a.At(i-1), b.At(i-1)
		if math.IsNaN(av) || math.IsNaN(bv) || math.IsNaN(ap) || math.IsNaN(bp) {
			out[i] = math.NaN()
			continue
		}
		if ap <= bp && av > bv {
			out[i] = 1
		} else {
			out[i] = 0
		}
	}
	r, _ := a.WithValues(out)
	return r, nil
}

// crossdown implements CROSSDOWN(a, b): 1 on the bar where a transitions
// from >= b to < b, 0 otherwise.
func crossdown(args []domainInd.Arg) (series.Series, error) {
	if err := requireArgs("CROSSDOWN", len(args), 2); err != nil {
		return series.Series{}, err
	}
	anchor, _ := firstSeries(args)
	a, err := asSeries("CROSSDOWN", 0, args[0], anchor)
	if err != nil {
		return series.Series{}, err
	}
	b, err := asSeries("CROSSDOWN", 1, args[1], anchor)
	if err != nil {
		return series.Series{}, err
	}
	if a.Len() != b.Len() {
		return series.Series{}, fmtAlignError("CROSSDOWN")
	}

	out := make([]float64, a.Len())
	for i := 0; i < a.Len(); i++ {
		if i == 0 {
			out[i] = math.NaN()
			continue
		}
		av, bv := a.At(i), b.At(i)
		ap, bp := a.At(i-1), b.At(i-1)
		if math.IsNaN(av) || math.IsNaN(bv) || math.IsNaN(ap) || math.IsNaN(bp) {
			out[i] = math.NaN()
			continue
		}
		if ap >= bp && av < bv {
			out[i] = 1
		} else {
			out[i] = 0
		}
	}
	r, _ := a.WithValues(out)
	return r, nil
}

// longcross implements LONGCROSS(a, b, n): a CROSS where a has stayed strictly
// above b for the n previous bars before the cross point.
func longcross(args []domainInd.Arg) (series.Series, error) {
	a, b, n, err := longCrossArgs(args)
	if err != nil {
		return series.Series{}, err
	}

	out := make([]float64, a.Len())
	for i := 0; i < a.Len(); i++ {
		if i < n+1 {
			out[i] = math.NaN()
			continue
		}
		held := true
		for k := 1; k <= n; k++ {
			if !(a.At(i-k) > b.At(i-k)) {
				held = false
				break
			}
		}
		if !held {
			out[i] = 0
			continue
		}
		if a.At(i-n-1) <= b.At(i-n-1) {
			out[i] = 1
		} else {
			out[i] = 0
		}
	}
	r, _ := a.WithValues(out)
	return r, nil
}

// tdxLongCross signals on the current bar after n bars strictly below b.
func tdxLongCross(args []domainInd.Arg) (series.Series, error) {
	a, b, n, err := longCrossArgs(args)
	if err != nil {
		return series.Series{}, err
	}
	out := make([]float64, a.Len())
	below, unknown := 0, 0
	for i := range out {
		x, y := a.At(i), b.At(i)
		missing := math.IsNaN(x) || math.IsNaN(y) || math.IsInf(x, 0) || math.IsInf(y, 0)
		if missing || i < n || (x > y && unknown > 0 && below+unknown == n) {
			out[i] = math.NaN()
		} else if x > y && below == n {
			out[i] = 1
		}
		if i >= n {
			prevX, prevY := a.At(i-n), b.At(i-n)
			if math.IsNaN(prevX) || math.IsNaN(prevY) || math.IsInf(prevX, 0) || math.IsInf(prevY, 0) {
				unknown--
			} else if prevX < prevY {
				below--
			}
		}
		if missing {
			unknown++
		} else if x < y {
			below++
		}
	}
	return a.WithValues(out)
}

func longCrossArgs(args []domainInd.Arg) (series.Series, series.Series, int, error) {
	if err := requireArgs("LONGCROSS", len(args), 3); err != nil {
		return series.Series{}, series.Series{}, 0, err
	}
	anchor, _ := firstSeries(args)
	a, err := asSeries("LONGCROSS", 0, args[0], anchor)
	if err != nil {
		return series.Series{}, series.Series{}, 0, err
	}
	b, err := asSeries("LONGCROSS", 1, args[1], anchor)
	if err != nil {
		return series.Series{}, series.Series{}, 0, err
	}
	n, err := asInt("LONGCROSS", 2, args[2])
	if err != nil {
		return series.Series{}, series.Series{}, 0, err
	}
	if a.Len() != b.Len() {
		return series.Series{}, series.Series{}, 0, fmtAlignError("LONGCROSS")
	}
	return a, b, n, nil
}

// filterSignal implements FILTER(signal, n): suppress repeated 1s within n
// bars of a previous 1.
func filterSignal(args []domainInd.Arg) (series.Series, error) {
	if err := requireArgs("FILTER", len(args), 2); err != nil {
		return series.Series{}, err
	}
	anchor, _ := firstSeries(args)
	s, err := asSeries("FILTER", 0, args[0], anchor)
	if err != nil {
		return series.Series{}, err
	}
	n, err := asInt("FILTER", 1, args[1])
	if err != nil {
		return series.Series{}, err
	}

	out := make([]float64, s.Len())
	cooldown := 0
	for i := 0; i < s.Len(); i++ {
		v := s.At(i)
		if math.IsNaN(v) {
			out[i] = math.NaN()
			continue
		}
		if cooldown > 0 {
			cooldown--
			out[i] = 0
			continue
		}
		if v != 0 {
			out[i] = 1
			cooldown = n
		} else {
			out[i] = 0
		}
	}
	r, _ := s.WithValues(out)
	return r, nil
}

// every implements EVERY(condition, n): true when condition has been true for
// every bar in the trailing n-bar window.
func every(args []domainInd.Arg) (series.Series, error) {
	if err := requireArgs("EVERY", len(args), 2); err != nil {
		return series.Series{}, err
	}
	anchor, _ := firstSeries(args)
	cond, err := asSeries("EVERY", 0, args[0], anchor)
	if err != nil {
		return series.Series{}, err
	}
	n, err := asInt("EVERY", 1, args[1])
	if err != nil {
		return series.Series{}, err
	}
	return windowBool(cond, n, true), nil
}

// exist implements EXIST(condition, n): true when condition was true at least
// once in the trailing n-bar window.
func exist(args []domainInd.Arg) (series.Series, error) {
	if err := requireArgs("EXIST", len(args), 2); err != nil {
		return series.Series{}, err
	}
	anchor, _ := firstSeries(args)
	cond, err := asSeries("EXIST", 0, args[0], anchor)
	if err != nil {
		return series.Series{}, err
	}
	n, err := asInt("EXIST", 1, args[1])
	if err != nil {
		return series.Series{}, err
	}
	return windowBool(cond, n, false), nil
}

func windowBool(cond series.Series, n int, requireAll bool) series.Series {
	out := make([]float64, cond.Len())
	hits, misses, unknown := 0, 0, 0
	update := func(v float64, delta int) {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			unknown += delta
		} else if v != 0 {
			hits += delta
		} else {
			misses += delta
		}
	}
	for i := range out {
		update(cond.At(i), 1)
		if i >= n {
			update(cond.At(i-n), -1)
		}
		out[i] = math.NaN()
		if i+1 < n {
			continue
		}
		if requireAll {
			if misses > 0 {
				out[i] = 0
			} else if unknown == 0 {
				out[i] = 1
			}
		} else {
			if hits > 0 {
				out[i] = 1
			} else if unknown == 0 {
				out[i] = 0
			}
		}
	}
	result, _ := cond.WithValues(out)
	return result
}
