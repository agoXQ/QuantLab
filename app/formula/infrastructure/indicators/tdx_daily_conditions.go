package indicators

import (
	"math"

	domainInd "github.com/agoXQ/QuantLab/app/formula/domain/indicators"
	"github.com/agoXQ/QuantLab/app/formula/domain/series"
)

func tdxDirection(args []domainInd.Arg) (series.Series, error) {
	in, err := windowArgs("UPDOWN", args, 1)
	if err != nil {
		return series.Series{}, err
	}
	s := in[0]
	out := unknownSeries(s.Len())
	for i := 1; i < len(out); i++ {
		out[i] = compareDirection(s.At(i), s.At(i-1))
	}
	return s.WithValues(out)
}

func compareDirection(a, b float64) float64 {
	switch {
	case !finite(a) || !finite(b):
		return math.NaN()
	case a > b:
		return 1
	case a < b:
		return -1
	default:
		return 0
	}
}

func tdxConsecutive(name string, argc int, direction float64) domainInd.Indicator {
	return func(args []domainInd.Arg) (series.Series, error) {
		in, err := windowArgs(name, args, argc)
		if err != nil {
			return series.Series{}, err
		}
		s := in[0]
		out := unknownSeries(s.Len())
		lastFalse, lastUnknown := -1, -1
		for i := range out {
			comparison := math.NaN()
			if argc == 3 {
				comparison = compareDirection(s.At(i), in[1].At(i))
			} else if i > 0 {
				comparison = compareDirection(s.At(i), s.At(i-1))
			}
			switch {
			case math.IsNaN(comparison):
				lastUnknown = i
			case comparison != direction:
				lastFalse = i
			}
			n, ok := periodAt(in[argc-1], i)
			if !ok || n == 0 {
				continue
			}
			start := i + 1 - n
			if lastFalse >= max(0, start) {
				out[i] = 0
			} else if start >= 0 && lastUnknown < start {
				out[i] = 1
			}
		}
		return s.WithValues(out)
	}
}

func tdxConditionInterval(name string, all bool) domainInd.Indicator {
	return func(args []domainInd.Arg) (series.Series, error) {
		in, err := windowArgs(name, args, 3)
		if err != nil {
			return series.Series{}, err
		}
		s := in[0]
		out := unknownSeries(s.Len())
		hits, misses, unknown := make([]int, s.Len()+1), make([]int, s.Len()+1), make([]int, s.Len()+1)
		first := -1
		for i := range out {
			hits[i+1], misses[i+1], unknown[i+1] = hits[i], misses[i], unknown[i]
			switch v := s.At(i); {
			case !finite(v):
				unknown[i+1]++
			case v == 0:
				misses[i+1]++
			default:
				hits[i+1]++
			}
			if finite(s.At(i)) && first < 0 {
				first = i
			}
			older, a := periodAt(in[1], i)
			newer, b := periodAt(in[2], i)
			if !a || !b || (older > 0 && older < newer) || newer > i {
				continue
			}
			lower, upper := i-older, i-newer+1
			complete := lower >= 0
			if older == 0 {
				lower = first
				complete = false
			}
			lower = max(0, lower)
			if first < 0 || lower >= upper {
				continue
			}
			if all && misses[upper] > misses[lower] {
				out[i] = 0
			} else if !all && hits[upper] > hits[lower] {
				out[i] = 1
			} else {
				if older == 0 {
					complete = allowHistory(args[0], i)
				} else if !complete && i == s.Len()-1 {
					allowHistory(args[0], i)
				}
				if complete && unknown[upper] == unknown[lower] {
					out[i] = 0
					if all {
						out[i] = 1
					}
				}
			}
		}
		return s.WithValues(out)
	}
}

func tdxIfNot(args []domainInd.Arg) (series.Series, error) {
	in, err := windowArgs("IFN", args, 3)
	if err != nil {
		return series.Series{}, err
	}
	out := unknownSeries(in[0].Len())
	for i := range out {
		if x := in[0].At(i); finite(x) {
			if x == 0 {
				out[i] = in[1].At(i)
			} else {
				out[i] = in[2].At(i)
			}
		}
	}
	return in[0].WithValues(out)
}

func tdxValueWhen(args []domainInd.Arg) (series.Series, error) {
	in, err := windowArgs("VALUEWHEN", args, 2)
	if err != nil {
		return series.Series{}, err
	}
	out := unknownSeries(in[0].Len())
	last := math.NaN()
	seen := false
	for i := range out {
		cond := in[0].At(i)
		if !finite(cond) {
			last = math.NaN()
		} else if cond != 0 {
			last = in[1].At(i)
			seen = true
		}
		out[i] = last
	}
	if !seen && len(out) > 0 {
		allowHistory(args[0], len(out)-1)
	}
	return in[0].WithValues(out)
}
