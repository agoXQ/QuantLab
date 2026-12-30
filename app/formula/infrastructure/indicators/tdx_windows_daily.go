package indicators

import (
	"math"
	"math/big"
	"sort"

	"github.com/agoXQ/QuantLab/app/formula/domain/function"
	domainInd "github.com/agoXQ/QuantLab/app/formula/domain/indicators"
	"github.com/agoXQ/QuantLab/app/formula/domain/series"
)

// windowArgs keeps pointwise parameters on the same daily time axis as X.
func windowArgs(name string, args []domainInd.Arg, argc int) ([]series.Series, error) {
	if err := requireArgs(name, len(args), argc); err != nil {
		return nil, err
	}
	anchor, _ := firstSeries(args)
	out := make([]series.Series, argc)
	for i, arg := range args {
		value, err := asSeries(name, i, arg, anchor)
		if err != nil {
			return nil, err
		}
		if !value.AlignedWith(anchor) {
			return nil, fmtAlignError(name)
		}
		out[i] = value
	}
	return out, nil
}

func periodAt(s series.Series, i int) (int, bool) {
	v := s.At(i)
	if !finite(v) || v < 0 || v >= float64(math.MaxInt) || math.Trunc(v) != v {
		return 0, false
	}
	return int(v), true
}

func unknownSeries(n int) []float64 {
	out := make([]float64, n)
	for i := range out {
		out[i] = math.NaN()
	}
	return out
}

func allowHistory(arg domainInd.Arg, sample int) bool {
	return arg.HistoryStart != nil && arg.HistoryStart(sample)
}

func tdxDateFilter(args []domainInd.Arg) (series.Series, error) {
	input, err := windowArgs("TFILT", args, 5)
	if err != nil {
		return series.Series{}, err
	}
	s := input[0]
	values := unknownSeries(s.Len())
	for i := range values {
		day := float64(function.TDExchangeDate(s.TimeAt(i)))
		if input[2].At(i) == 0 && input[4].At(i) == 0 && input[1].At(i) <= day && day <= input[3].At(i) {
			values[i] = s.At(i)
		}
	}
	return s.WithValues(values)
}

func tdxSignalPosition(name string, argc int) domainInd.Indicator {
	return func(args []domainInd.Arg) (series.Series, error) {
		input, err := windowArgs(name, args, argc)
		if err != nil {
			return series.Series{}, err
		}
		condition := input[0]
		values := unknownSeries(condition.Len())
		hits := make([]int, 0)
		windowStart, lastUnknown, count, start := 0, -1, 0, -1
		firstUnknown, hasValue := -1, false
		for i := range values {
			x := condition.At(i)
			if !finite(x) {
				lastUnknown = i
				if hasValue && firstUnknown < 0 {
					firstUnknown = i
				}
				count = 0
			} else if x != 0 {
				hits = append(hits, i)
				count++
				if start < 0 {
					start = i
				}
			} else {
				count = 0
			}
			hasValue = hasValue || finite(x)
			switch name {
			case "BARSLASTCOUNT":
				if finite(x) && (x == 0 || (count <= i && lastUnknown < i-count) ||
					(count == i+1 && allowHistory(args[0], i))) {
					values[i] = float64(count)
				}
			case "BARSSINCE":
				if allowHistory(args[0], i) && start >= 0 && (firstUnknown < 0 || firstUnknown > start) {
					values[i] = float64(i - start)
				}
			case "BARSLASTS":
				n, valid := periodAt(input[1], i)
				if valid && n > 0 {
					if n <= len(hits) {
						hit := hits[len(hits)-n]
						if lastUnknown < hit {
							values[i] = float64(i - hit)
						}
					} else if i == condition.Len()-1 {
						allowHistory(args[0], i)
					}
				}
			case "BARSSINCEN":
				n, valid := periodAt(input[1], i)
				if !valid || n == 0 {
					continue
				}
				if n > i+1 {
					if i == condition.Len()-1 {
						allowHistory(args[0], i)
					}
					continue
				}
				lower := i + 1 - n
				// The validator restricts the documented window to a constant.
				for windowStart < len(hits) && hits[windowStart] < lower {
					windowStart++
				}
				if windowStart < len(hits) && lastUnknown < lower {
					values[i] = float64(i - hits[windowStart])
				}
			}
		}
		return condition.WithValues(values)
	}
}

func tdxRank(name string, high bool) domainInd.Indicator {
	return func(args []domainInd.Arg) (series.Series, error) {
		input, err := windowArgs(name, args, 2)
		if err != nil {
			return series.Series{}, err
		}
		s := input[0]
		out := unknownSeries(s.Len())
		first := -1
		for i := range out {
			current := s.At(i)
			if !finite(current) {
				continue
			}
			if first < 0 {
				first = i
			}
			p, valid := periodAt(input[1], i)
			if !valid {
				continue
			}
			if p > i+1 {
				allowHistory(args[0], i)
				continue
			}
			start := i + 1 - p
			if p == 0 && allowHistory(args[0], i) {
				start = first
			}
			if start > i {
				continue
			}
			rank := 1.0
			for j := start; j < i; j++ {
				if v := s.At(j); !finite(v) {
					rank = math.NaN()
					break
				} else if (high && v > current) || (!high && v < current) {
					rank++
				}
			}
			out[i] = rank
		}
		return s.WithValues(out)
	}
}

func tdxRangeAge(name string, high bool) domainInd.Indicator {
	return func(args []domainInd.Arg) (series.Series, error) {
		input, err := windowArgs(name, args, 1)
		if err != nil {
			return series.Series{}, err
		}
		s := input[0]
		out := unknownSeries(s.Len())
		stack := make([]int, 0)
		first, lastUnknown := -1, -1
		for i := range out {
			v := s.At(i)
			if !finite(v) {
				if first >= 0 {
					lastUnknown = i
				}
				stack = stack[:0]
				continue
			}
			if first < 0 {
				first = i
			}
			for len(stack) > 0 {
				prev := s.At(stack[len(stack)-1])
				if (high && prev >= v) || (!high && prev <= v) {
					break
				}
				stack = stack[:len(stack)-1]
			}
			if len(stack) > 0 {
				out[i] = float64(i - stack[len(stack)-1])
			} else if lastUnknown < 0 && allowHistory(args[0], i) {
				out[i] = float64(i - first + 1)
			}
			stack = append(stack, i)
		}
		return s.WithValues(out)
	}
}

func tdxFindExtreme(name string, high, bars bool) domainInd.Indicator {
	return func(args []domainInd.Arg) (series.Series, error) {
		input, err := windowArgs(name, args, 4)
		if err != nil {
			return series.Series{}, err
		}
		s := input[0]
		out := unknownSeries(s.Len())
		indices := make([]int, 0, s.Len())
		for i := range out {
			offset, p := periodAt(input[1], i)
			width, q := periodAt(input[2], i)
			rank, r := periodAt(input[3], i)
			if !p || !q || !r || rank < 1 || rank > width {
				continue
			}
			if offset > i || width > i+1-offset {
				if i == s.Len()-1 {
					allowHistory(args[0], i)
				}
				continue
			}
			end := i - offset
			indices = indices[:0]
			for j := end; j > end-width; j-- {
				if !finite(s.At(j)) {
					break
				}
				indices = append(indices, j)
			}
			if len(indices) != width {
				continue
			}
			sort.SliceStable(indices, func(j, k int) bool {
				a, b := s.At(indices[j]), s.At(indices[k])
				if high {
					return a > b
				}
				return a < b
			})
			best := indices[rank-1]
			out[i] = s.At(best)
			if bars {
				out[i] = float64(i - best)
			}
		}
		return s.WithValues(out)
	}
}

func tdxWindowAggregate(name string, fallback domainInd.Indicator) domainInd.Indicator {
	return func(args []domainInd.Arg) (series.Series, error) {
		if fallback != nil && len(args) == 2 && args[1].Kind == domainInd.ArgKindNumber && args[1].Number > 0 {
			out, err := fallback(args)
			if err == nil && !out.Empty() && args[1].Number > float64(out.Len()) {
				allowHistory(args[0], out.Len()-1)
			}
			return out, err
		}
		argc := 2
		if name == "HHVLLV" {
			argc = 4
		}
		input, err := windowArgs(name, args, argc)
		if err != nil {
			return series.Series{}, err
		}
		s := input[0]
		out := unknownSeries(s.Len())
		first, lastMissing := -1, -1
		prefix := historyAggregate{best: -1, product: 1}
		for i := range out {
			if finite(s.At(i)) {
				if first < 0 {
					first = i
				}
				prefix.add(s, i)
			} else if first >= 0 {
				lastMissing = i
			}
			if first < 0 {
				continue
			}
			var lower, upper int
			high := name == "HHV" || name == "HHVBARS"
			if name == "HHVLLV" {
				mode, a := periodAt(input[1], i)
				older, b := periodAt(input[2], i)
				newer, c := periodAt(input[3], i)
				if !a || !b || !c || mode > 1 || newer > i || older > i || (older > 0 && older < newer) {
					continue
				}
				upper = i - newer
				lower = i - older
				high = mode == 0
				if older == 0 {
					if !allowHistory(args[0], i) {
						continue
					}
					lower = first
				}
			} else {
				n, ok := periodAt(input[1], i)
				if !ok || n > i+1 {
					continue
				}
				upper, lower = i, i+1-n
				if n == 0 {
					if allowHistory(args[0], i) && lastMissing < first {
						out[i] = prefix.value(name, i, high)
					}
					continue
				}
			}
			if lower > upper || lower < first {
				continue
			}
			aggregate := historyAggregate{best: -1, product: 1}
			valid := true
			for j := lower; j <= upper; j++ {
				if !finite(s.At(j)) {
					valid = false
					break
				}
				aggregate.add(s, j)
			}
			if valid {
				out[i] = aggregate.value(name, i, high)
			}
		}
		return s.WithValues(out)
	}
}

type historyAggregate struct {
	best, lowPosition, highPosition int
	low, high, sum, product         float64
}

func (a *historyAggregate) add(s series.Series, i int) {
	v := s.At(i)
	if a.best < 0 || v <= a.low {
		a.low, a.lowPosition = v, i
	}
	if a.best < 0 || v >= a.high {
		a.high, a.highPosition = v, i
	}
	a.best = i
	a.sum += v
	if v == 0 {
		a.product = 0
	} else if a.product != 0 {
		a.product *= v
	}
}

func (a historyAggregate) value(name string, i int, high bool) float64 {
	switch name {
	case "SUM":
		return validNumber(a.sum)
	case "MULAR":
		return validNumber(a.product)
	case "HHVBARS":
		return float64(i - a.highPosition)
	case "LLVBARS":
		return float64(i - a.lowPosition)
	}
	if high {
		return a.high
	}
	return a.low
}

func validNumber(v float64) float64 {
	if finite(v) {
		return v
	}
	return math.NaN()
}

func tdxSumBars(name string, extend bool) domainInd.Indicator {
	return func(args []domainInd.Arg) (series.Series, error) {
		input, err := windowArgs(name, args, 2)
		if err != nil {
			return series.Series{}, err
		}
		s := input[0]
		out := unknownSeries(s.Len())
		first := -1
		for i := range out {
			if !finite(s.At(i)) {
				continue
			}
			if first < 0 {
				first = i
			}
			target := input[1].At(i)
			if !finite(target) {
				continue
			}
			total, magnitude := 0.0, math.Abs(target)
			var exact, bound *big.Rat
			for j := i; j >= first; j-- {
				if !finite(s.At(j)) {
					break
				}
				total += s.At(j)
				magnitude += math.Abs(s.At(j))
				reached := total >= target
				// Only switch to decimal arithmetic when the rounding error could
				// change the comparison. Never use the error bound as extra credit.
				if exact != nil {
					exact.Add(exact, decimalValue(s.At(j)))
				} else if !finite(total) || math.Abs(total-target) <= magnitude*(float64(i-j+3)*0x1p-51)+math.SmallestNonzeroFloat64*float64(i-j+3) {
					exact, bound = new(big.Rat), decimalValue(target)
					for k := j; k <= i; k++ {
						exact.Add(exact, decimalValue(s.At(k)))
					}
				}
				if exact != nil {
					reached = exact.Cmp(bound) >= 0
				}
				if reached {
					out[i] = float64(i - j + 1)
					break
				}
				if j == first && (extend || i == s.Len()-1) {
					if allowHistory(args[0], i) && extend {
						out[i] = float64(i - first + 1)
					}
				}
			}
		}
		return s.WithValues(out)
	}
}

func (l *library) registerTDXHistory() {
	l.register("REFV", refV)
	l.register("TFILT", tdxDateFilter)
	for name, argc := range map[string]int{"BARSSINCE": 1, "BARSLASTCOUNT": 1, "BARSLASTS": 2, "BARSSINCEN": 2} {
		l.register(name, tdxSignalPosition(name, argc))
	}
	l.register("HOD", tdxRank("HOD", true))
	l.register("LOD", tdxRank("LOD", false))
	l.register("TOPRANGE", tdxRangeAge("TOPRANGE", true))
	l.register("LOWRANGE", tdxRangeAge("LOWRANGE", false))
	l.register("FINDHIGH", tdxFindExtreme("FINDHIGH", true, false))
	l.register("FINDHIGHBARS", tdxFindExtreme("FINDHIGHBARS", true, true))
	l.register("FINDLOW", tdxFindExtreme("FINDLOW", false, false))
	l.register("FINDLOWBARS", tdxFindExtreme("FINDLOWBARS", false, true))
	l.register("SUMBARS", tdxSumBars("SUMBARS", true))
	l.register("SUMBARSX", tdxSumBars("SUMBARSX", false))
	l.register("MULAR", tdxWindowAggregate("MULAR", nil))
	l.register("HHVLLV", tdxWindowAggregate("HHVLLV", nil))
	for name, legacy := range map[string]domainInd.Indicator{"SUM": sum, "HHV": hhv, "LLV": llv, "HHVBARS": hhvbars, "LLVBARS": llvbars} {
		l.register("TDX_"+name, tdxWindowAggregate(name, legacy))
	}
}
