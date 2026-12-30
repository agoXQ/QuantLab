package indicators

import (
	"fmt"
	"math"

	domainInd "github.com/agoXQ/QuantLab/app/formula/domain/indicators"
	"github.com/agoXQ/QuantLab/app/formula/domain/series"
)

// Stateful functions need an exact seed. A retained suffix alone cannot
// recreate the same state as a replay beginning on the first trading bar.
func tdxFromHistory(input series.Series, coverage domainInd.Arg) bool {
	return input.Empty() || allowHistory(coverage, input.Len()-1)
}

func tdxSmooth(name string, argc int) domainInd.Indicator {
	return func(args []domainInd.Arg) (series.Series, error) {
		in, err := windowArgs(name, args, argc)
		if err != nil {
			return series.Series{}, err
		}
		s := in[0]
		out := unknownSeries(s.Len())
		if !tdxFromHistory(s, args[0]) {
			return s.WithValues(out)
		}
		if name == "EXPMEMA" {
			n, err := asInt(name, 1, args[1])
			if err != nil {
				return series.Series{}, err
			}
			return seededSmoothing(s, n, 2/(float64(n)+1)), nil
		}

		prev := math.NaN()
		start := 0
		// A dynamic smoothing weight can change independently of the input.
		// Only literal weights, bound to this exact node, can be resumed.
		cur := args[0].Smooth
		for _, arg := range args[1:] {
			if arg.Kind != domainInd.ArgKindNumber {
				cur = nil
			}
		}
		if cur != nil {
			cur.Mu.Lock()
			defer cur.Mu.Unlock()
			for start < min(cur.Input.Len(), s.Len()) && cur.Input.TimeAt(start).Equal(s.TimeAt(start)) && math.Float64bits(cur.Input.At(start)) == math.Float64bits(s.At(start)) {
				start++
			}
			if start > 0 {
				copy(out[:start], cur.Output)
				prev = out[start-1]
			}
			defer func() { cur.Input = s; cur.Output = out }()
		}
		for i := start; i < len(out); i++ {
			x := s.At(i)
			alpha, beta, valid := tdxSmoothingWeights(name, in, i)
			if !valid || !finite(x) {
				prev = math.NaN()
				continue
			}
			if !finite(prev) {
				prev = x
			} else {
				prev = validNumber(alpha*x + beta*prev)
			}
			out[i] = prev
		}
		return s.WithValues(out)
	}
}

func tdxSmoothingWeights(name string, input []series.Series, i int) (alpha, beta float64, ok bool) {
	switch name {
	case "TMA":
		a, b := input[1].At(i), input[2].At(i)
		return b, a, finite(a) && finite(b) && a < 1 && b < 1
	case "DMA", "AMA":
		a := input[1].At(i)
		return a, 1 - a, finite(a) && a < 1 && (a > 0 || name == "AMA")
	default:
		n, valid := periodAt(input[1], i)
		if !valid || n == 0 {
			return 0, 0, false
		}
		a := 2 / (float64(n) + 1)
		if name == "MEMA" {
			a = 1 / float64(n)
		}
		return a, 1 - a, true
	}
}

type sarState struct {
	rising       bool
	sar, extreme float64
	acceleration float64
}

func tdxSAR(name string, turns bool) domainInd.Indicator {
	return func(args []domainInd.Arg) (series.Series, error) {
		// The evaluator supplies the implicit HIGH and LOW inputs.
		if err := requireArgs(name, len(args), 5); err != nil {
			return series.Series{}, err
		}
		high, low := args[0].Series, args[1].Series
		if !high.AlignedWith(low) {
			return series.Series{}, fmtAlignError(name)
		}
		period, err := asInt(name, 2, args[2])
		if err != nil {
			return series.Series{}, err
		}
		step, err := asFloat(name, 3, args[3])
		if err != nil {
			return series.Series{}, err
		}
		limit, err := asFloat(name, 4, args[4])
		if err != nil {
			return series.Series{}, err
		}
		if period < 2 || !finite(step) || !finite(limit) || step <= 0 || limit < step || limit > 100 {
			return series.Series{}, fmt.Errorf("%s: expected N >= 2 and 0 < step <= limit <= 100", name)
		}
		step /= 100
		limit /= 100
		out := unknownSeries(high.Len())
		if !tdxFromHistory(high, args[0]) {
			return high.WithValues(out)
		}
		count := 0
		highest, lowest := 0.0, 0.0
		var state sarState
		for i := range out {
			h, l := high.At(i), low.At(i)
			if !finite(h) || !finite(l) || h < l {
				count = 0
				continue
			}
			turn := 0.0
			switch {
			case count == 0:
				highest, lowest = h, l
			case count < period:
				highest, lowest = max(h, highest), min(l, lowest)
			default:
				turn = state.advance(h, l, max(high.At(i-1), high.At(i-2)), min(low.At(i-1), low.At(i-2)), step, limit)
			}
			count++
			if count < period {
				continue
			}
			if count == period {
				start := i + 1 - period
				state = sarState{rising: h+l >= high.At(start)+low.At(start), acceleration: step}
				state.sar, state.extreme = highest, lowest
				if state.rising {
					state.sar, state.extreme = lowest, highest
				}
			}
			out[i] = state.sar
			if turns {
				out[i] = turn
			}
		}
		return high.WithValues(out)
	}
}

func (s *sarState) advance(high, low, previousHigh, previousLow, step, limit float64) float64 {
	projected := s.sar + s.acceleration*(s.extreme-s.sar)
	if s.rising {
		s.sar = min(projected, previousLow)
		if low < s.sar {
			s.sar, s.extreme, s.acceleration, s.rising = max(s.extreme, high), low, step, false
			return -1
		}
		if high > s.extreme {
			s.extreme = high
			s.acceleration = min(s.acceleration+step, limit)
		}
		return 0
	}
	s.sar = max(projected, previousHigh)
	if high > s.sar {
		s.sar, s.extreme, s.acceleration, s.rising = min(s.extreme, low), high, step, true
		return 1
	}
	if low < s.extreme {
		s.extreme = low
		s.acceleration = min(s.acceleration+step, limit)
	}
	return 0
}
