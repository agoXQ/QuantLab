package evaluator

import (
	"context"
	"math"
	"strings"

	"github.com/agoXQ/QuantLab/app/formula/domain/ast"
	"github.com/agoXQ/QuantLab/app/formula/domain/compiler"
	eval "github.com/agoXQ/QuantLab/app/formula/domain/evaluator"
	"github.com/agoXQ/QuantLab/app/formula/domain/series"
	"github.com/agoXQ/QuantLab/pkg/replaymetrics"
)

// A custom indicator library can give MA different semantics. Only libraries
// explicitly providing the equivalent last-point operation may opt in.
type dailyMeanLibrary interface {
	LastMA(series.Samples, int) float64
}

type closeOperand struct {
	constant bool
	number   float64
	period   int // 0 denotes the raw close
	memo     *eval.DailyMeanColumn
}

func isClose(node ast.Node) bool {
	id, ok := node.(*ast.Identifier)
	return ok && (strings.EqualFold(id.Name, "CLOSE") || strings.EqualFold(id.Name, "C"))
}

func parseCloseOperand(node ast.Node) (closeOperand, bool) {
	if isClose(node) {
		return closeOperand{}, true
	}
	switch n := node.(type) {
	case *ast.NumberLiteral:
		return closeOperand{constant: true, number: n.Value}, !math.IsNaN(n.Value) && !math.IsInf(n.Value, 0)
	case *ast.FunctionCall:
		if strings.EqualFold(n.Name, "MA") && len(n.Args) == 2 && isClose(n.Args[0]) {
			if p, ok := n.Args[1].(*ast.NumberLiteral); ok && p.Value > 0 && float64(int(p.Value)) == p.Value {
				return closeOperand{period: int(p.Value)}, true
			}
		}
	}
	return closeOperand{}, false
}

func (v closeOperand) last(i int, s series.Samples, lib dailyMeanLibrary) float64 {
	if v.constant {
		return v.number
	}
	if v.period > 0 {
		if v.memo != nil && v.memo.Ready {
			return v.memo.Values[i]
		}
		x := lib.LastMA(s, v.period)
		if v.memo != nil {
			v.memo.Values[i] = x
		}
		return x
	}
	if s.Len() == 0 {
		return math.NaN()
	}
	return s.At(s.Len() - 1)
}

// Returning nil, nil declines the whole expression. Never combine partially
// optimised subtrees with a full-series or history-sensitive evaluation.
func (e *evaluator) dailyFilter(ctx context.Context, plan *compiler.ExecutionPlan, port eval.DailyClosePort, req eval.BarsRequest) (*eval.Result, error) {
	lib, ok := e.indicators.(dailyMeanLibrary)
	if !ok || plan.PlanType != compiler.PlanTypeFilter {
		return nil, nil
	}
	root := plan.Root
	if p, ok := root.(*ast.Program); ok && len(p.Statements) == 1 {
		root = p.Statements[0]
	}
	expr, ok := root.(*ast.BinaryExpression)
	if !ok {
		return nil, nil
	}
	switch expr.Operator {
	case ">", "<", ">=", "<=", "=", "==", "!=":
	default:
		return nil, nil
	}
	left, lok := parseCloseOperand(expr.Left)
	right, rok := parseCloseOperand(expr.Right)
	if !lok || !rok || left.constant && right.constant {
		return nil, nil
	}

	if left.period > 0 {
		left.memo = port.MeanColumn(req, left.period)
	}
	if right.period > 0 {
		right.memo = port.MeanColumn(req, right.period)
	}
	values := make([]value, len(req.StockCodes))
	for i, code := range req.StockCodes {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		s := port.DailyClose(req, code)
		x := left.last(i, s, lib)
		y := x
		if left.period == 0 || left.period != right.period {
			y = right.last(i, s, lib)
		}
		values[i] = numberValue(comparePoint(x, y, expr.Operator))
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	replaymetrics.Add(ctx, "fast_evals", 1)
	for i, op := range []closeOperand{left, right} {
		if op.period == 0 {
			continue
		}
		if op.memo != nil && op.memo.Ready || i == 1 && left.period == right.period {
			replaymetrics.Add(ctx, "ma_hits", int64(len(values)))
			continue
		}
		if op.memo != nil {
			op.memo.Ready = true
		}
		replaymetrics.Add(ctx, "ma_points", int64(len(values)))
	}
	result := reduceResult(plan, req.StockCodes, values)
	result.DailySnapshotID = eval.DailySnapshot(ctx)
	return result, nil
}
