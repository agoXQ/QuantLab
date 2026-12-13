package function

import (
	"fmt"

	"github.com/agoXQ/QuantLab/app/formula/domain/ast"
)

func TDXDailyCompany() []FunctionDefinition {
	n := ArgDef{Name: "offset", ArgType: TypeNumber, Required: true}
	kind := ArgDef{Name: "type", ArgType: TypeNumber, Required: true}
	return []FunctionDefinition{
		{Name: "MAINBUSINESS", Category: CategoryMarketData, ReturnType: TypeStringSeries,
			Description:      "输出已披露主营业务名称，按行业、产品、地区优先选用可见分项。",
			DataDependencies: []string{"fina_mainbz", "disclosure_date"}},
		{Name: "SPLIT", Category: CategoryMarketData, ReturnType: TypeSeries,
			Description: "从 0 开始倒数权息事件。0 送转/(1+每股送转)，1 税前每股现金分红（元）。",
			Args:        []ArgDef{n, kind}, DataDependencies: []string{"dividend", "trade_cal"}},
		{Name: "SPLITBARS", Category: CategoryMarketData, ReturnType: TypeSeries,
			Description: "从 0 开始倒数权息事件。0 送转，1 现金，2 任一。从生效后的首根实际日线计数。",
			Args:        []ArgDef{n, kind}, DataDependencies: []string{"dividend", "trade_cal"}},
		{Name: "DIVFACTOR", Category: CategoryMarketData, ReturnType: TypeSeries,
			Description: "0 随行情复权模式，1 等比前复权（以末根日线为锚），2 等比后复权。",
			Args:        []ArgDef{kind}, DataDependencies: []string{"adj_factor"}},
	}
}

var companyFunctions = func() map[string]FunctionDefinition {
	out := make(map[string]FunctionDefinition)
	for _, def := range TDXDailyCompany() {
		out[def.Name] = def
	}
	return out
}()

func TDXCompany(name string) (FunctionDefinition, bool) {
	def, ok := companyFunctions[name]
	return def, ok
}

func ValidateTDXCompany(call *ast.FunctionCall) error {
	def, ok := TDXCompany(call.Name)
	if !ok {
		return nil
	}
	if len(call.Args) != len(def.Args) {
		return fmt.Errorf("需要 %d 个参数", len(def.Args))
	}
	switch call.Name {
	case "SPLIT", "SPLITBARS":
		lastType := 1
		if call.Name == "SPLITBARS" {
			lastType = 2
		}
		if !integerLiteralIn(call.Args[0], 0, 6000) || !integerLiteralIn(call.Args[1], 0, lastType) {
			return fmt.Errorf("需要非负事件序号和 0–%d 类型的整数常量", lastType)
		}
	case "DIVFACTOR":
		if !integerLiteralIn(call.Args[0], 0, 2) {
			return fmt.Errorf("需要 0–2 的复权类型整数常量")
		}
	}
	return nil
}
