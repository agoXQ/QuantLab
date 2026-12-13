package evaluator

import (
	"fmt"
	"math"
	"math/big"
	"strconv"
	"strings"
	"time"

	"github.com/agoXQ/QuantLab/app/formula/domain/ast"
	domainErrors "github.com/agoXQ/QuantLab/app/formula/domain/errors"
	"github.com/agoXQ/QuantLab/app/formula/domain/series"
	"golang.org/x/text/encoding/simplifiedchinese"
)

type textValue struct {
	scalar   series.StringValue
	sequence *series.StringSeries
}

func stringValue(v series.StringValue) value {
	return value{kind: valueKindString, text: &textValue{scalar: v}}
}

func stringSeriesValue(timestamps []time.Time, samples []series.StringValue) (value, error) {
	s, err := series.NewStringSeries(timestamps, samples)
	if err != nil {
		return value{}, err
	}
	return value{kind: valueKindString, text: &textValue{sequence: s}}, nil
}

func (v value) acceptsString() bool {
	return v.kind == valueKindString || v.kind == valueKindUnknown
}

// i < 0 represents a snapshot of the last observation.
func (v value) stringAt(i int) series.StringValue {
	if v.kind != valueKindString {
		return series.StringValue{}
	}
	if v.text.sequence == nil {
		return v.text.scalar
	}
	if i < 0 {
		return v.text.sequence.Last()
	}
	return v.text.sequence.At(i)
}

func (v value) numberAt(i int) float64 {
	if i >= 0 && v.kind == valueKindSeries {
		return v.ser.At(i)
	}
	return v.asNumber()
}

type sampleAxis interface {
	Len() int
	TimeAt(int) time.Time
	Timestamps() []time.Time
}

func (v value) sampleAxis() sampleAxis {
	switch {
	case v.kind == valueKindSeries:
		return v.ser
	case v.kind == valueKindString && v.text.sequence != nil:
		return v.text.sequence
	default:
		return nil
	}
}

func stringAxes(args []value) (sampleAxis, error) {
	var first sampleAxis
	for _, arg := range args {
		axis := arg.sampleAxis()
		if axis == nil {
			continue
		}
		if first == nil {
			first = axis
			continue
		}
		if first.Len() != axis.Len() {
			return nil, fmt.Errorf("string arguments must share the same trading dates")
		}
		for i := 0; i < first.Len(); i++ {
			if !first.TimeAt(i).Equal(axis.TimeAt(i)) {
				return nil, fmt.Errorf("string arguments must share the same trading dates")
			}
		}
	}
	return first, nil
}

func (e *evaluator) evalTDXString(c *stockContext, call *ast.FunctionCall, arity int) (value, error) {
	if len(call.Args) != arity {
		return value{}, domainErrors.NewError(domainErrors.ErrInvalidArgCount, fmt.Sprintf("%s expects %d arguments", call.Name, arity))
	}
	args := make([]value, arity)
	for i, arg := range call.Args {
		out, err := e.evalNode(c, arg)
		if err != nil {
			return value{}, err
		}
		args[i] = out
	}
	switch call.Name {
	case "CON2STR", "VAR2STR":
		if args[0].kind == valueKindString || args[1].kind == valueKindString {
			return value{}, stringTypeError(call.Name)
		}
		if call.Name == "CON2STR" {
			return stringValue(formatTDXNumber(args[0].asNumber(), args[1].asNumber())), nil
		}
		return makeTextOutput(args, c.timestamps, func(i int) series.StringValue {
			return formatTDXNumber(args[0].numberAt(i), args[1].numberAt(i))
		})
	case "STR2CON":
		if !args[0].acceptsString() {
			return value{}, stringTypeError(call.Name)
		}
		return makeNumericOutput(args, func(i int) float64 {
			s := args[0].stringAt(i)
			if !s.Valid {
				return math.NaN()
			}
			f, ok := parseTDXNumber(s.Text)
			if !ok {
				c.conversionWarnings++
				return math.NaN()
			}
			return f
		})
	case "STRLEN":
		if !args[0].acceptsString() {
			return value{}, stringTypeError(call.Name)
		}
		s := args[0].stringAt(-1)
		if !s.Valid {
			return numberValue(math.NaN()), nil
		}
		encoded, err := simplifiedchinese.GBK.NewEncoder().String(s.Text)
		if err != nil {
			return numberValue(math.NaN()), nil
		}
		return numberValue(float64(len(encoded))), nil
	case "SUBSTR":
		if !args[0].acceptsString() || args[1].kind == valueKindString || args[2].kind == valueKindString {
			return value{}, stringTypeError(call.Name)
		}
		return makeTextOutput(args, nil, func(i int) series.StringValue {
			return sliceTDXString(args[0].stringAt(i), args[1].numberAt(i), args[2].numberAt(i))
		})
	case "STRSPACE":
		if !args[0].acceptsString() {
			return value{}, stringTypeError(call.Name)
		}
		terms := []value{args[0], stringValue(series.StringValue{Text: " ", Valid: true})}
		return makeTextOutput(terms, nil, func(i int) series.StringValue { return joinTDXStrings(terms, i) })
	case "STRCAT", "STRCAT6", "VARCAT", "VARCAT6":
		for _, arg := range args {
			if !arg.acceptsString() {
				return value{}, stringTypeError(call.Name)
			}
		}
		if call.Name == "STRCAT" || call.Name == "STRCAT6" {
			return stringValue(joinTDXStrings(args, -1)), nil
		}
		return makeTextOutput(args, c.timestamps, func(i int) series.StringValue {
			return joinTDXStrings(args, i)
		})
	case "STRCMP", "FINDSTR":
		return stringPredicate(args[0], args[1], call.Name)
	}
	return value{}, domainErrors.NewError(domainErrors.ErrUnknownFunction, call.Name)
}

func stringTypeError(name string) error {
	return domainErrors.NewError(domainErrors.ErrTypeError, fmt.Sprintf("%s: invalid argument types for string operation", name))
}

func makeTextOutput(args []value, fallback func() []time.Time, sample func(int) series.StringValue) (value, error) {
	axis, err := stringAxes(args)
	if err != nil {
		return value{}, err
	}
	if axis == nil && fallback == nil {
		return stringValue(sample(-1)), nil
	}
	var ts []time.Time
	if axis == nil {
		ts = fallback()
	} else {
		ts = axis.Timestamps()
	}
	out := make([]series.StringValue, len(ts))
	for i := range out {
		out[i] = sample(i)
	}
	return stringSeriesValue(ts, out)
}

func makeNumericOutput(args []value, sample func(int) float64) (value, error) {
	axis, err := stringAxes(args)
	if err != nil {
		return value{}, err
	}
	if axis == nil {
		return numberValue(sample(-1)), nil
	}
	out := make([]float64, axis.Len())
	for i := range out {
		out[i] = sample(i)
	}
	nums, err := series.NewSeries(axis.Timestamps(), out)
	return seriesValue(nums), err
}

func stringPredicate(a, b value, op string) (value, error) {
	if !a.acceptsString() || !b.acceptsString() {
		return value{}, stringTypeError(op)
	}
	switch op {
	case "=", "==", "!=", "STRCMP", "FINDSTR":
		return makeNumericOutput([]value{a, b}, func(i int) float64 {
			left, right := a.stringAt(i), b.stringAt(i)
			if !left.Valid || !right.Valid {
				return math.NaN()
			}
			match := left.Text == right.Text
			switch op {
			case "FINDSTR":
				match = strings.Contains(left.Text, right.Text)
			case "!=":
				match = !match
			}
			if match {
				return 1
			}
			return 0
		})
	default:
		return value{}, stringTypeError(op)
	}
}

func formatTDXNumber(x, digits float64) series.StringValue {
	if math.IsNaN(x) || math.IsInf(x, 0) || !validStringIndex(digits) || digits > 323 {
		return series.StringValue{}
	}
	// Use the shortest decimal representation to preserve decimal ties.
	r, _ := new(big.Rat).SetString(strconv.FormatFloat(x, 'g', -1, 64))
	return series.StringValue{Text: r.FloatString(int(digits)), Valid: true}
}

func parseTDXNumber(s string) (float64, bool) {
	s = strings.TrimSpace(s)
	if strings.ContainsFunc(s, func(c rune) bool {
		return !strings.ContainsRune("0123456789+-.eE", c)
	}) {
		return 0, false
	}
	v, err := strconv.ParseFloat(s, 64)
	return v, err == nil && !math.IsNaN(v) && !math.IsInf(v, 0)
}

const maxFormulaStringBytes = 64 << 10

func joinTDXStrings(args []value, i int) series.StringValue {
	var out strings.Builder
	for _, arg := range args {
		s := arg.stringAt(i)
		if !s.Valid || len(s.Text) > maxFormulaStringBytes-out.Len() {
			return series.StringValue{}
		}
		out.WriteString(s.Text)
	}
	return series.StringValue{Text: out.String(), Valid: true}
}

func validStringIndex(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v >= 0 && math.Trunc(v) == v
}

func sliceTDXString(v series.StringValue, start, length float64) series.StringValue {
	if !v.Valid || !validStringIndex(start) || start < 1 || !validStringIndex(length) {
		return series.StringValue{}
	}
	encoded, err := simplifiedchinese.GBK.NewEncoder().String(v.Text)
	if err != nil {
		return series.StringValue{}
	}
	if start > float64(len(encoded)) || length == 0 {
		return series.StringValue{Valid: true}
	}
	from := int(start) - 1
	to := from + int(min(length, float64(len(encoded)-from)))
	if !gbkBoundary(encoded, from) || !gbkBoundary(encoded, to) {
		return series.StringValue{}
	}
	text, err := simplifiedchinese.GBK.NewDecoder().String(encoded[from:to])
	return series.StringValue{Text: text, Valid: err == nil}
}

func gbkBoundary(s string, target int) bool {
	i := 0
	for i < target {
		if s[i] >= 0x81 && s[i] <= 0xfe {
			i += 2
		} else {
			i++
		}
	}
	return i == target
}

// REF over strings uses the same trailing, nonnegative offsets as numeric REF.
func (e *evaluator) evalStringReference(c *stockContext, call *ast.FunctionCall, source value) (value, error) {
	offset, err := e.evalNode(c, call.Args[1])
	if err != nil {
		return value{}, err
	}
	if offset.kind == valueKindString {
		return value{}, stringTypeError(call.Name)
	}
	axis, err := stringAxes([]value{source, offset})
	if err != nil {
		return value{}, err
	}
	var ts []time.Time
	if axis != nil {
		ts = axis.Timestamps()
	} else {
		ts = c.timestamps()
	}
	out := make([]series.StringValue, len(ts))
	for i := range out {
		n := offset.numberAt(i)
		switch {
		case math.IsNaN(n):
			continue
		case !validStringIndex(n):
			return value{}, domainErrors.NewError(domainErrors.ErrInvalidArgCount, "string reference offset must be a nonnegative integer")
		case n <= float64(i):
			out[i] = source.stringAt(i - int(n))
		case call.Name == "REFV":
			c.requireHistoryStart(i)
		}
	}
	return stringSeriesValue(ts, out)
}
