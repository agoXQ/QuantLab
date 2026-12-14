package breadth

import (
	"math"
	"math/big"
)

var Periods = []int{5, 20, 60, 250}

type Feature struct {
	Reason           string
	Mean, Max, Min   string
	Above, High, Low bool
}
type point struct {
	i int
	v *big.Rat
}
type series struct {
	sum      big.Rat
	max, min []point
}
type Window struct {
	count, gap, factor int
	values             [250]*big.Rat
	series             [4]series
}

func positive(s string) *big.Rat {
	v, ok := new(big.Rat).SetString(s)
	if !ok || v.Sign() <= 0 {
		return nil
	}
	return v
}
func queue(q []point, p point, sign int) []point {
	for len(q) > 0 && q[len(q)-1].v.Cmp(p.v)*sign <= 0 {
		q = q[:len(q)-1]
	}
	return append(q, p)
}
func (w *Window) Add(price, factor string, halt bool) []Feature {
	fs := make([]Feature, len(Periods))
	if halt {
		for j := range fs {
			fs[j].Reason = "halt"
		}
		return fs
	}
	w.count++
	i := w.count
	v, k := positive(price), positive(factor)
	if v == nil {
		w.gap = i
		v = new(big.Rat)
	} else if k == nil {
		w.factor = i
		v = new(big.Rat)
	} else {
		v.Mul(v, k)
	}
	for j, n := range Periods {
		s := &w.series[j]
		f := &fs[j]
		start := i - n
		if start > 0 {
			s.sum.Sub(&s.sum, w.values[start%250])
		}
		s.sum.Add(&s.sum, v)
		if len(s.max) > 0 && s.max[0].i <= start {
			s.max = s.max[1:]
		}
		if len(s.min) > 0 && s.min[0].i <= start {
			s.min = s.min[1:]
		}
		switch {
		case i < n:
			f.Reason = "short"
		case w.gap > start:
			f.Reason = "gap"
		case w.factor > start:
			f.Reason = "factor"
		default:
			var tmp big.Rat
			denom := big.NewRat(int64(n), 1)
			f.Above = tmp.Mul(v, denom).Cmp(&s.sum) > 0
			f.Mean = tmp.Quo(&s.sum, denom.Mul(denom, k)).FloatString(6)
			if n > 5 {
				hi, lo := s.max[0].v, s.min[0].v
				f.High = v.Cmp(hi) > 0
				f.Low = v.Cmp(lo) < 0
				f.Max = tmp.Quo(hi, k).FloatString(6)
				f.Min = tmp.Quo(lo, k).FloatString(6)
			}
		}
		s.max = queue(s.max, point{i, v}, 1)
		s.min = queue(s.min, point{i, v}, -1)
	}
	w.values[i%250] = v
	return fs
}
func Delta(a, b, c, d int) float64 {
	return math.Round(1000*float64(int64(a)*int64(d)-int64(c)*int64(b))/float64(int64(b)*int64(d))) / 10
}
