package indicators

import (
	"math"

	domainInd "github.com/agoXQ/QuantLab/app/formula/domain/indicators"
	"github.com/agoXQ/QuantLab/app/formula/domain/series"
)

// ma implements MA(series, period): simple moving average.
func ma(args []domainInd.Arg) (series.Series, error) {
	if err := requireArgs("MA", len(args), 2); err != nil {
		return series.Series{}, err
	}
	anchor, _ := firstSeries(args)
	s, err := asSeries("MA", 0, args[0], anchor)
	if err != nil {
		return series.Series{}, err
	}
	n, err := asInt("MA", 1, args[1])
	if err != nil {
		return series.Series{}, err
	}
	return rollingMean(s, n), nil
}

// wma implements WMA(series, period): linearly weighted moving average with
// larger weights assigned to more recent bars.
func wma(args []domainInd.Arg) (series.Series, error) {
	if err := requireArgs("WMA", len(args), 2); err != nil {
		return series.Series{}, err
	}
	anchor, _ := firstSeries(args)
	s, err := asSeries("WMA", 0, args[0], anchor)
	if err != nil {
		return series.Series{}, err
	}
	n, err := asInt("WMA", 1, args[1])
	if err != nil {
		return series.Series{}, err
	}
	return rollingWeightedMean(s, n), nil
}

// avg is an alias for MA. Kept as a separate registration so future versions
// can diverge if the DSL semantics change.
func avg(args []domainInd.Arg) (series.Series, error) {
	if err := requireArgs("AVG", len(args), 2); err != nil {
		return series.Series{}, err
	}
	return ma(args)
}

// sum implements SUM(series, n): rolling sum.
func sum(args []domainInd.Arg) (series.Series, error) {
	if err := requireArgs("SUM", len(args), 2); err != nil {
		return series.Series{}, err
	}
	anchor, _ := firstSeries(args)
	s, err := asSeries("SUM", 0, args[0], anchor)
	if err != nil {
		return series.Series{}, err
	}
	n, err := asInt("SUM", 1, args[1])
	if err != nil {
		return series.Series{}, err
	}
	return rollingSum(s, n), nil
}

// std implements STD(series, n): rolling sample standard deviation.
func std(args []domainInd.Arg) (series.Series, error) {
	if err := requireArgs("STD", len(args), 2); err != nil {
		return series.Series{}, err
	}
	anchor, _ := firstSeries(args)
	s, err := asSeries("STD", 0, args[0], anchor)
	if err != nil {
		return series.Series{}, err
	}
	n, err := asInt("STD", 1, args[1])
	if err != nil {
		return series.Series{}, err
	}
	return rollingStd(s, n), nil
}

// hhv implements HHV(series, n): highest value over a rolling window.
func hhv(args []domainInd.Arg) (series.Series, error) {
	if err := requireArgs("HHV", len(args), 2); err != nil {
		return series.Series{}, err
	}
	anchor, _ := firstSeries(args)
	s, err := asSeries("HHV", 0, args[0], anchor)
	if err != nil {
		return series.Series{}, err
	}
	n, err := asInt("HHV", 1, args[1])
	if err != nil {
		return series.Series{}, err
	}
	return rollingExtreme(s, n, true), nil
}

// llv implements LLV(series, n): lowest value over a rolling window.
func llv(args []domainInd.Arg) (series.Series, error) {
	if err := requireArgs("LLV", len(args), 2); err != nil {
		return series.Series{}, err
	}
	anchor, _ := firstSeries(args)
	s, err := asSeries("LLV", 0, args[0], anchor)
	if err != nil {
		return series.Series{}, err
	}
	n, err := asInt("LLV", 1, args[1])
	if err != nil {
		return series.Series{}, err
	}
	return rollingExtreme(s, n, false), nil
}

// hhvbars implements HHVBARS(series, n): bars since the highest value in the
// trailing n-bar window. The current bar is 0.
func hhvbars(args []domainInd.Arg) (series.Series, error) {
	if err := requireArgs("HHVBARS", len(args), 2); err != nil {
		return series.Series{}, err
	}
	anchor, _ := firstSeries(args)
	s, err := asSeries("HHVBARS", 0, args[0], anchor)
	if err != nil {
		return series.Series{}, err
	}
	n, err := asInt("HHVBARS", 1, args[1])
	if err != nil {
		return series.Series{}, err
	}
	return rollingExtremeBars(s, n, true), nil
}

// llvbars implements LLVBARS(series, n): bars since the lowest value in the
// trailing n-bar window. The current bar is 0.
func llvbars(args []domainInd.Arg) (series.Series, error) {
	if err := requireArgs("LLVBARS", len(args), 2); err != nil {
		return series.Series{}, err
	}
	anchor, _ := firstSeries(args)
	s, err := asSeries("LLVBARS", 0, args[0], anchor)
	if err != nil {
		return series.Series{}, err
	}
	n, err := asInt("LLVBARS", 1, args[1])
	if err != nil {
		return series.Series{}, err
	}
	return rollingExtremeBars(s, n, false), nil
}

// count implements COUNT(condition, n): number of true samples in the
// trailing window of length n.
func count(args []domainInd.Arg) (series.Series, error) {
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
	// Exact counts require a full window of known observations.
	c, missing := 0, 0
	update := func(v float64, delta int) {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			missing += delta
		} else if v != 0 {
			c += delta
		}
	}
	for i := 0; i < cond.Len(); i++ {
		update(cond.At(i), 1)
		if i >= n {
			update(cond.At(i-n), -1)
		}
		if i+1 < n || missing > 0 {
			out[i] = math.NaN()
		} else {
			out[i] = float64(c)
		}
	}

	return cond.WithValues(out)
}

// --- shared helpers ---

// meanAt preserves the legacy oldest-to-newest addition order. A sliding
// sum with subtraction can change a comparison at a rounding boundary.
func meanAt(s series.Series, borrowed series.Samples, end, n int) float64 {
	if n <= 0 || end < n {
		return math.NaN()
	}
	var acc float64
	add := func(v float64) bool {
		if math.IsNaN(v) {
			return false
		}
		acc += v
		return true
	}
	// Keep full-series access concrete. An indirect method call on every
	// historical sample doubles the cost of rollingMean for a 60-bar MA.
	if borrowed == nil {
		for i := end - n; i < end; i++ {
			if !add(s.At(i)) {
				return math.NaN()
			}
		}
	} else {
		for i := end - n; i < end; i++ {
			if !add(borrowed.At(i)) {
				return math.NaN()
			}
		}
	}
	return acc / float64(n)
}

func (*library) LastMA(s series.Samples, n int) float64 {
	return meanAt(series.Series{}, s, s.Len(), n)
}

func rollingMean(s series.Series, n int) series.Series {
	out := make([]float64, s.Len())
	for i := range out {
		out[i] = meanAt(s, nil, i+1, n)
	}
	r, _ := s.WithValues(out)
	return r
}

func rollingWeightedMean(s series.Series, n int) series.Series {
	out := make([]float64, s.Len())
	denom := float64(n * (n + 1) / 2)
	for i := 0; i < s.Len(); i++ {
		if i+1 < n {
			out[i] = math.NaN()
			continue
		}
		var acc float64
		valid := true
		for j := i - n + 1; j <= i; j++ {
			v := s.At(j)
			if math.IsNaN(v) {
				valid = false
				break
			}
			weight := float64(j - (i - n + 1) + 1)
			acc += v * weight
		}
		if !valid {
			out[i] = math.NaN()
			continue
		}
		out[i] = acc / denom
	}
	r, _ := s.WithValues(out)
	return r
}

func rollingSum(s series.Series, n int) series.Series {
	out := make([]float64, s.Len())
	for i := 0; i < s.Len(); i++ {
		if i+1 < n {
			out[i] = math.NaN()
			continue
		}
		var acc float64
		valid := true
		for j := i - n + 1; j <= i; j++ {
			v := s.At(j)
			if math.IsNaN(v) {
				valid = false
				break
			}
			acc += v
		}
		if !valid {
			out[i] = math.NaN()
			continue
		}
		out[i] = acc
	}
	r, _ := s.WithValues(out)
	return r
}

func rollingStd(s series.Series, n int) series.Series {
	out := make([]float64, s.Len())
	for i := 0; i < s.Len(); i++ {
		if i+1 < n {
			out[i] = math.NaN()
			continue
		}
		var sum, sumSq float64
		valid := true
		for j := i - n + 1; j <= i; j++ {
			v := s.At(j)
			if math.IsNaN(v) {
				valid = false
				break
			}
			sum += v
			sumSq += v * v
		}
		if !valid {
			out[i] = math.NaN()
			continue
		}
		mean := sum / float64(n)
		variance := (sumSq - float64(n)*mean*mean) / float64(n-1)
		if variance < 0 {
			variance = 0
		}
		out[i] = math.Sqrt(variance)
	}
	r, _ := s.WithValues(out)
	return r
}

func rollingExtreme(s series.Series, n int, max bool) series.Series {
	return rollingExtrema(s, n, max, false)
}

func rollingExtremeBars(s series.Series, n int, max bool) series.Series {
	return rollingExtrema(s, n, max, true)
}

// A monotonic ring queue visits each index at most twice: O(bars) time
// and O(min(period, bars)) scratch space. Values preserve the oldest tie
// (including signed zero); bar distances preserve the most recent tie.
func rollingExtrema(s series.Series, n int, max, distance bool) series.Series {
	out := make([]float64, s.Len())
	// The planner often requests just period+1 bars. With only a handful
	// of complete windows, direct scanning is cheaper than building a queue.
	if s.Len()-n < 8 {
		for i := range out {
			out[i] = math.NaN()
			if i+1 < n {
				continue
			}
			best := i - n + 1
			valid := true
			for j := best; j <= i; j++ {
				v := s.At(j)
				if math.IsNaN(v) {
					valid = false
					break
				}
				previous := s.At(best)
				if (max && v > previous) || (!max && v < previous) || (distance && v == previous) {
					best = j
				}
			}
			if valid {
				if distance {
					out[i] = float64(i - best)
				} else {
					out[i] = s.At(best)
				}
			}
		}
		r, _ := s.WithValues(out)
		return r
	}
	queue := make([]int, min(n, s.Len()))
	head, size, lastNaN := 0, 0, -1
	for i := 0; i < s.Len(); i++ {
		start := i - n + 1
		if size > 0 && queue[head] < start {
			head = (head + 1) % len(queue)
			size--
		}
		v := s.At(i)
		if math.IsNaN(v) {
			lastNaN = i
		} else {
			for size > 0 {
				previous := s.At(queue[(head+size-1)%len(queue)])
				better := (max && v > previous) || (!max && v < previous)
				if !better && !(distance && v == previous) {
					break
				}
				size--
			}
			queue[(head+size)%len(queue)] = i
			size++
		}
		if start < 0 || lastNaN >= start {
			out[i] = math.NaN()
		} else if distance {
			out[i] = float64(i - queue[head])
		} else {
			out[i] = s.At(queue[head])
		}
	}
	r, _ := s.WithValues(out)
	return r
}
