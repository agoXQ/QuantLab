package evaluator

import (
	"fmt"
	"math"
	"strings"
	"time"

	domainAST "github.com/agoXQ/QuantLab/app/formula/domain/ast"
	domainErrors "github.com/agoXQ/QuantLab/app/formula/domain/errors"
	"github.com/agoXQ/QuantLab/app/formula/domain/series"
	"github.com/agoXQ/QuantLab/pkg/formulaprofile"
)

// evalBinary handles arithmetic, comparison, and boolean binary operators.
//
// The evaluator picks the cheapest representation: scalar-scalar produces a
// scalar, series-anything is broadcast against the series timestamps. This
// is the only place where heterogeneous types collapse, which keeps the rest
// of the AST traversal type-stable.
func (e *evaluator) evalBinary(c *stockContext, expr *domainAST.BinaryExpression) (value, error) {
	left, err := e.evalNode(c, expr.Left)
	if err != nil {
		return value{}, err
	}
	right, err := e.evalNode(c, expr.Right)
	if err != nil {
		return value{}, err
	}

	op := strings.ToUpper(expr.Operator)
	if left.kind == valueKindString || right.kind == valueKindString {
		return stringPredicate(left, right, op)
	}
	switch op {
	case "AND", "OR":
		return logicalCombine(left, right, op), nil
	case ">", "<", ">=", "<=", "=", "==", "!=":
		if c.runtime != nil && formulaprofile.FromContext(c.runtime.ctx) == formulaprofile.TDXDailyV1 &&
			left.kind != valueKindSeries && right.kind != valueKindSeries &&
			(math.IsNaN(left.asNumber()) || math.IsNaN(right.asNumber())) {
			return numberValue(math.NaN()), nil
		}
		return compareCombine(left, right, op), nil
	case "+", "-", "*", "/", "%":
		return arithmeticCombine(left, right, op)
	default:
		return value{}, domainErrors.NewError(domainErrors.ErrSyntaxError,
			fmt.Sprintf("evaluator: unsupported operator %s", expr.Operator))
	}
}

// evalUnary handles `-x` and `NOT x`.
func (e *evaluator) evalUnary(c *stockContext, expr *domainAST.UnaryExpression) (value, error) {
	v, err := e.evalNode(c, expr.Operand)
	if err != nil {
		return value{}, err
	}
	op := strings.ToUpper(expr.Operator)
	if v.kind == valueKindString {
		return value{}, stringTypeError(op)
	}
	switch op {
	case "NOT":
		if v.kind == valueKindSeries {
			return seriesValue(v.ser.Map(logicalNot)), nil
		}
		return logicalValue(logicalNot(v.asNumber())), nil
	case "-":
		switch v.kind {
		case valueKindNumber:
			return numberValue(-v.num), nil
		case valueKindBool:
			if v.bul {
				return numberValue(-1), nil
			}
			return numberValue(0), nil
		case valueKindSeries:
			return seriesValue(v.ser.Map(func(x float64) float64 { return -x })), nil
		}
	case "+":
		return v, nil
	}
	return value{}, domainErrors.NewError(domainErrors.ErrSyntaxError,
		fmt.Sprintf("evaluator: unsupported unary operator %s", expr.Operator))
}

// --- combinators ---

// Boolean series retain one value per bar. Unknown values use three-valued
// logic: false AND unknown is false; true OR unknown is true; NOT unknown
// remains unknown and cannot become an entry signal.
func logicalCombine(a, b value, op string) value {
	if a.kind != valueKindSeries && b.kind != valueKindSeries {
		return logicalValue(logicalScalar(a.asNumber(), b.asNumber(), op))
	}
	left, right := toSeries(a, b), toSeries(b, a)
	out := make([]float64, left.Len())
	for i := range out {
		out[i] = logicalScalar(left.At(i), right.At(i), op)
	}
	result, _ := left.WithValues(out)
	return seriesValue(result)
}

func logicalScalar(a, b float64, op string) float64 {
	unknownA, unknownB := math.IsNaN(a) || math.IsInf(a, 0), math.IsNaN(b) || math.IsInf(b, 0)
	if op == "AND" {
		if (!unknownA && a == 0) || (!unknownB && b == 0) {
			return 0
		}
	} else {
		if (!unknownA && a != 0) || (!unknownB && b != 0) {
			return 1
		}
	}
	if unknownA || unknownB {
		return math.NaN()
	}
	if op == "AND" {
		return 1
	}
	return 0
}

func logicalNot(v float64) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return math.NaN()
	}
	if v == 0 {
		return 1
	}
	return 0
}

func compareCombine(a, b value, op string) value {
	if a.kind == valueKindSeries || b.kind == valueKindSeries {
		s := compareSeries(a, b, op)
		return seriesValue(s)
	}
	return boolValue(compareScalar(a.asNumber(), b.asNumber(), op))
}

func compareSeries(a, b value, op string) series.Series {
	left := toSeries(a, b)
	right := toSeries(b, a)
	out := make([]float64, left.Len())
	for i := 0; i < left.Len(); i++ {
		out[i] = comparePoint(left.At(i), right.At(i), op)
	}
	r, _ := left.WithValues(out)
	return r
}

func comparePoint(x, y float64, op string) float64 {
	if math.IsNaN(x) || math.IsNaN(y) {
		return math.NaN()
	}
	if compareScalar(x, y, op) {
		return 1
	}
	return 0
}

func compareScalar(x, y float64, op string) bool {
	if math.IsNaN(x) || math.IsNaN(y) {
		return false
	}
	switch op {
	case ">":
		return x > y
	case "<":
		return x < y
	case ">=":
		return x >= y
	case "<=":
		return x <= y
	case "=", "==":
		return x == y
	case "!=":
		return x != y
	}
	return false
}

func arithmeticCombine(a, b value, op string) (value, error) {
	if a.kind == valueKindSeries || b.kind == valueKindSeries {
		left := toSeries(a, b)
		right := toSeries(b, a)
		out := make([]float64, left.Len())
		for i := 0; i < left.Len(); i++ {
			r, err := scalarArithmetic(left.At(i), right.At(i), op)
			if err != nil {
				return value{}, err
			}
			out[i] = r
		}
		r, _ := left.WithValues(out)
		return seriesValue(r), nil
	}
	r, err := scalarArithmetic(a.asNumber(), b.asNumber(), op)
	if err != nil {
		return value{}, err
	}
	return numberValue(r), nil
}

func scalarArithmetic(x, y float64, op string) (float64, error) {
	if math.IsNaN(x) || math.IsNaN(y) {
		return math.NaN(), nil
	}
	switch op {
	case "+":
		return x + y, nil
	case "-":
		return x - y, nil
	case "*":
		return x * y, nil
	case "/":
		if y == 0 {
			return math.NaN(), nil
		}
		return x / y, nil
	case "%":
		if y == 0 {
			return math.NaN(), nil
		}
		return float64(int64(x) % int64(y)), nil
	default:
		return math.NaN(), domainErrors.NewError(domainErrors.ErrSyntaxError,
			fmt.Sprintf("evaluator: unsupported arithmetic %s", op))
	}
}

// toSeries returns v as a Series. When v is scalar, it is broadcast against
// the timestamps of the companion value.
func toSeries(v, anchor value) series.Series {
	if v.kind == valueKindSeries {
		return v.ser
	}
	var ts []time.Time
	if anchor.kind == valueKindSeries {
		ts = anchor.ser.Timestamps()
	}
	return series.Repeat(ts, v.asNumber())
}

func logicalValue(v float64) value {
	if math.IsNaN(v) {
		return numberValue(v)
	}
	return boolValue(v != 0)
}
