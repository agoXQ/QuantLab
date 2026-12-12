package function

import (
	"fmt"

	"github.com/agoXQ/QuantLab/app/formula/domain/ast"
	"github.com/agoXQ/QuantLab/app/formula/domain/variable"
)

const (
	Finance  = "FINANCE"
	DynaInfo = "DYNAINFO"

	DynaInfoAmountDescription = "盘后日线：93 上一根日 K 线成交额，94 最近三根日 K 线成交额（含当日）。单位为元。"
)

func IsNumberedFunction(name string) bool {
	return name == Finance || name == DynaInfo
}

// ExpandNumberedCall maps supported codes to ordinary series expressions.
// The caller retains the original function call for source-level inspection.
func ExpandNumberedCall(call *ast.FunctionCall) (ast.Node, error) {
	if !IsNumberedFunction(call.Name) {
		return nil, nil
	}
	if len(call.Args) != 1 {
		return nil, fmt.Errorf("%s 需要且仅接受一个整数编号", call.Name)
	}
	code, ok := call.Args[0].(*ast.NumberLiteral)
	if !ok {
		return nil, fmt.Errorf("%s 需要整数编号常量", call.Name)
	}

	var field string
	switch call.Name {
	case Finance:
		switch code.Value {
		case 1:
			field = variable.DailyTotalShares
		case 7:
			field = variable.DailyFloatShares
		case 40:
			field = variable.DailyFloatCap
		case 46:
			field = variable.DailyFreeShares
		}
	case DynaInfo:
		switch code.Value {
		case 26:
			field = variable.DailyUpperLimit
		case 27:
			field = variable.DailyLowerLimit
		case 93:
			return amountCall("REF", 1), nil
		case 94:
			return amountCall("SUM", 3), nil
		}
	}
	if field == "" {
		return nil, fmt.Errorf("%s 暂不支持编号 %g", call.Name, code.Value)
	}
	return &ast.Identifier{Name: field}, nil
}

func amountCall(name string, n float64) *ast.FunctionCall {
	return &ast.FunctionCall{Name: name, Args: []ast.Node{
		&ast.Identifier{Name: "AMOUNT"},
		&ast.NumberLiteral{Value: n},
	}}
}
