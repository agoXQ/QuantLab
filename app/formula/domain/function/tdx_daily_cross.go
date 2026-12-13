package function

import (
	"fmt"

	"github.com/agoXQ/QuantLab/app/formula/domain/ast"
)

const (
	CalcStockIndex = "CALCSTOCKINDEX"
	HorCalc        = "HORCALC"
	InSort         = "INSORT"
	InSum          = "INSUM"
)

func TDXDailyCross() []FunctionDefinition {
	arg := func(name, typ string) ArgDef { return ArgDef{Name: name, ArgType: typ, Required: true} }
	block, name, line := arg("block", TypeString), arg("indicator", TypeString), arg("output", TypeNumber)
	members := []string{"tdx_index", "tdx_member", "index_member_all", "index_weight", "stock_basic"}
	return []FunctionDefinition{
		{Name: CalcStockIndex, Category: CategoryMarketData, ReturnType: TypeSeries,
			Description:      "在指定证券上计算同日期的命名指标输出。指标名和从 1 开始的输出序号使用常量。",
			DataDependencies: []string{"daily_price", "formula_library"},
			Args:             []ArgDef{arg("code", TypeString), name, line}},
		{Name: HorCalc, Category: CategoryMarketData, ReturnType: TypeSeries,
			Description:      "按当日成分统计日线字段。字段 100–106 为高、开、低、收、量、涨幅和金额。方式 0 求和、1 降序、2 加权均值。",
			DataDependencies: append(append([]string{}, members...), "daily_price", "daily_basic"),
			Args:             []ArgDef{block, arg("field", TypeNumber), arg("mode", TypeNumber), arg("weight", TypeNumber)}},
		{Name: InSort, Category: CategoryMarketData, ReturnType: TypeSeries,
			Description:      "按当日成分的指定指标输出排名。0 降序，1 升序。同值按完整证券代码排序。",
			DataDependencies: append(append([]string{}, members...), "formula_library"),
			Args:             []ArgDef{block, name, line, arg("direction", TypeNumber)}},
		{Name: InSum, Category: CategoryMarketData, ReturnType: TypeSeries,
			Description:      "按当日成分统计指定指标输出。0 求和、1 均值、2 最大、3 最小、4 最大值成分序号、5 最小值成分序号。",
			DataDependencies: append(append([]string{}, members...), "formula_library"),
			Args:             []ArgDef{block, name, line, arg("mode", TypeNumber)}},
	}
}

var crossDefinitions = func() map[string]FunctionDefinition {
	out := make(map[string]FunctionDefinition)
	for _, def := range TDXDailyCross() {
		out[def.Name] = def
	}
	return out
}()

func TDXCross(name string) (FunctionDefinition, bool) {
	def, ok := crossDefinitions[name]
	return def, ok
}

func ValidateTDXCross(call *ast.FunctionCall) error {
	def, ok := TDXCross(call.Name)
	if !ok {
		return nil
	}
	if len(call.Args) != len(def.Args) {
		return fmt.Errorf("需要 %d 个参数", len(def.Args))
	}
	switch call.Name {
	case HorCalc:
		if !integerLiteralIn(call.Args[1], 100, 106) || !integerLiteralIn(call.Args[2], 0, 2) || !integerLiteralIn(call.Args[3], 0, 4) {
			return fmt.Errorf("字段、计算方式与权重须为 100–106、0–2、0–4 的整数常量")
		}
	default:
		name, ok := call.Args[1].(*ast.StringLiteral)
		if !ok || name.Value == "" || len(name.Value) > 128 || !integerLiteralIn(call.Args[2], 1, 128) {
			return fmt.Errorf("指标名与 1–128 的输出序号须为常量")
		}
	}
	if call.Name == InSort && !integerLiteralIn(call.Args[3], 0, 1) {
		return fmt.Errorf("方向须为 0（降序）或 1（升序）")
	}
	if call.Name == InSum && !integerLiteralIn(call.Args[3], 0, 5) {
		return fmt.Errorf("统计方式须为 0–5 的整数常量")
	}
	return nil
}
