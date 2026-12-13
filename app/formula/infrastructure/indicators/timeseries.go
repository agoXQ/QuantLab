package indicators

import (
	"fmt"
	"math"

	domainInd "github.com/agoXQ/QuantLab/app/formula/domain/indicators"
	"github.com/agoXQ/QuantLab/app/formula/domain/series"
)

// ref implements REF(series, n): the value of `series` n bars earlier.
// n may be a scalar or a per-bar series, which supports formulas such as
// REF(condition, BARSLAST(condition)+1). REF(s, 0) returns s.
func ref(args []domainInd.Arg) (series.Series, error) {
	if err := requireArgs("REF", len(args), 2); err != nil {
		return series.Series{}, err
	}
	anchor, _ := firstSeries(args)
	s, err := asSeries("REF", 0, args[0], anchor)
	if err != nil {
		return series.Series{}, err
	}
	if args[1].Kind == domainInd.ArgKindSeries && !s.AlignedWith(args[1].Series) {
		return series.Series{}, fmt.Errorf("REF arg 2: offset series is not aligned with input")
	}

	out := make([]float64, s.Len())
	for i := 0; i < s.Len(); i++ {
		n, defined, err := refOffsetAt(args[1], i)
		if err != nil {
			return series.Series{}, err
		}
		if !defined {
			out[i] = math.NaN()
			continue
		}
		if i-n < 0 || i-n >= s.Len() {
			out[i] = math.NaN()
			continue
		}
		out[i] = s.At(i - n)
	}
	r, _ := s.WithValues(out)
	return r, nil
}

func refV(args []domainInd.Arg) (series.Series, error) {
	out, err := ref(args)
	if err != nil || out.Empty() {
		return out, err
	}
	i := out.Len() - 1
	offset, defined, _ := refOffsetAt(args[1], i)
	if defined && offset > i {
		allowHistory(args[0], i)
	}
	return out, nil
}

func refOffsetAt(arg domainInd.Arg, index int) (int, bool, error) {
	var raw float64
	switch arg.Kind {
	case domainInd.ArgKindNumber:
		raw = arg.Number
	case domainInd.ArgKindSeries:
		raw = arg.Series.At(index)
	default:
		return 0, false, fmt.Errorf("REF arg 2: expected Number or Series offset")
	}

	// An undefined dynamic offset yields an undefined sample, rather than
	// failing the entire stock. This is expected before BARSLAST has a seed.
	if math.IsNaN(raw) {
		return 0, false, nil
	}
	if math.IsInf(raw, 0) {
		return 0, false, fmt.Errorf("REF arg 2: offset must be finite")
	}
	n := int(raw)
	if float64(n) != raw {
		return 0, false, fmt.Errorf("REF arg 2: offset must be an integer, got %v", raw)
	}
	if n < 0 {
		return 0, false, fmt.Errorf("REF arg 2: future offset is not allowed, got %d", n)
	}
	return n, true, nil
}

// barslast implements BARSLAST(condition): number of bars since condition was
// last true. Output is NaN until at least one true sample is observed.
func barslast(args []domainInd.Arg) (series.Series, error) {
	if err := requireArgs("BARSLAST", len(args), 1); err != nil {
		return series.Series{}, err
	}
	anchor, _ := firstSeries(args)
	cond, err := asSeries("BARSLAST", 0, args[0], anchor)
	if err != nil {
		return series.Series{}, err
	}

	out := make([]float64, cond.Len())
	last := -1
	for i := 0; i < cond.Len(); i++ {
		v := cond.At(i)
		if !math.IsNaN(v) && v != 0 {
			last = i
		}
		if last < 0 {
			out[i] = math.NaN()
		} else {
			out[i] = float64(i - last)
		}
	}
	r, _ := cond.WithValues(out)
	return r, nil
}
