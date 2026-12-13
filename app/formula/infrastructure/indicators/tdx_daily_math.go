package indicators

import (
	"fmt"
	"math"
	"math/big"
	"strconv"

	domainInd "github.com/agoXQ/QuantLab/app/formula/domain/indicators"
	"github.com/agoXQ/QuantLab/app/formula/domain/series"
)

func (l *library) registerTDXDailyMath() {
	for name, fn := range map[string]func(float64) float64{
		"REVERSE": func(x float64) float64 { return -x },
		"ACOS":    math.Acos, "ASIN": math.Asin, "ATAN": math.Atan,
		"COS": math.Cos, "SIN": math.Sin, "TAN": math.Tan,
		"EXP": math.Exp, "LN": math.Log, "LOG": math.Log10, "SQRT": math.Sqrt,
		"CEILING": math.Ceil, "FLOOR": math.Floor, "INTPART": math.Trunc,
		"FRACPART": func(x float64) float64 { return x - math.Trunc(x) },
		"ROUND":    math.Round,
	} {
		l.register(name, numericPoints(name, 1, func(v []float64) float64 { return fn(v[0]) }))
	}

	l.register("POW", numericPoints("POW", 2, func(v []float64) float64 { return math.Pow(v[0], v[1]) }))
	l.register("MAX6", numericPoints("MAX6", 6, func(v []float64) float64 {
		return max(v[0], v[1], v[2], v[3], v[4], v[5])
	}))
	l.register("MIN6", numericPoints("MIN6", 6, func(v []float64) float64 {
		return min(v[0], v[1], v[2], v[3], v[4], v[5])
	}))
	l.register("RANGE", numericPoints("RANGE", 3, func(v []float64) float64 {
		if v[1] < v[0] && v[0] < v[2] {
			return 1
		}
		return 0
	}))
	l.register("BETWEEN", numericPoints("BETWEEN", 3, func(v []float64) float64 {
		if min(v[1], v[2]) <= v[0] && v[0] <= max(v[1], v[2]) {
			return 1
		}
		return 0
	}))
	l.register("ROUND2", numericPoints("ROUND2", 2, func(v []float64) float64 {
		digits := v[1]
		if digits != math.Trunc(digits) || digits < 0 {
			return math.NaN()
		}
		if digits > 323 {
			return v[0]
		}
		return roundDecimal(decimalValue(v[0]), int(digits))
	}))
	l.register("ZTPRICE", numericPoints("ZTPRICE", 2, theoreticalLimit(1)))
	l.register("DTPRICE", numericPoints("DTPRICE", 2, theoreticalLimit(-1)))
}

func numericPoints(name string, argc int, fn func([]float64) float64) domainInd.Indicator {
	return func(args []domainInd.Arg) (series.Series, error) {
		if err := requireArgs(name, len(args), argc); err != nil {
			return series.Series{}, err
		}
		anchor, ok := firstSeries(args)
		if !ok {
			anchor = series.FromValues([]float64{0})
		}
		for j, arg := range args {
			if arg.Kind == domainInd.ArgKindSeries && !anchor.AlignedWith(arg.Series) {
				return series.Series{}, fmtAlignError(name)
			}
			if arg.Kind != domainInd.ArgKindSeries && arg.Kind != domainInd.ArgKindNumber {
				return series.Series{}, fmt.Errorf("%s arg %d: expected numeric input", name, j+1)
			}
		}
		values := make([]float64, anchor.Len())
		point := make([]float64, argc)
		for i := range values {
			values[i] = math.NaN()
			valid := true
			for j, arg := range args {
				point[j] = arg.Number
				if arg.Kind == domainInd.ArgKindSeries {
					point[j] = arg.Series.At(i)
				}
				valid = valid && finite(point[j])
			}
			if valid {
				v := fn(point)
				if finite(v) {
					values[i] = v
				}
			}
		}
		return anchor.WithValues(values)
	}
}

func finite(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }

func theoreticalLimit(direction int64) func([]float64) float64 {
	return func(v []float64) float64 {
		if v[0] <= 0 || v[1] < 0 || (direction < 0 && v[1] > 1) {
			return math.NaN()
		}
		factor := decimalValue(v[1])
		factor.Mul(factor, big.NewRat(direction, 1))
		factor.Add(factor, big.NewRat(1, 1))
		return roundDecimal(factor.Mul(factor, decimalValue(v[0])), 2)
	}
}

// Interpret the shortest decimal spelling of a price or literal before
// rounding. This keeps exact decimal ties (e.g. 1.005) out of binary error.
func decimalValue(v float64) *big.Rat {
	out, _ := new(big.Rat).SetString(strconv.FormatFloat(v, 'g', -1, 64))
	return out
}

func roundDecimal(v *big.Rat, digits int) float64 {
	out, _ := strconv.ParseFloat(v.FloatString(digits), 64)
	return out
}
