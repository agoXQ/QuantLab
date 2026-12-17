package function

import (
	"fmt"
	"strings"

	"github.com/agoXQ/QuantLab/app/formula/domain/ast"
)

func ReferenceFunctions() []FunctionDefinition {
	code := ArgDef{Name: "code", ArgType: TypeString, Required: true}
	return []FunctionDefinition{
		{Name: "INDEX_CLOSE", Description: "指定指数在共同交易日的已发布收盘价", Category: CategoryMarketData, ReturnType: TypeSeries, Args: []ArgDef{code}, DataDependencies: []string{"index_daily"}},
		{Name: "SECURITY", Description: "带市场后缀的证券收盘价，第二个参数为 CLOSE", Category: CategoryMarketData, ReturnType: TypeSeries, Args: []ArgDef{code, {Name: "field", ArgType: TypeSeries, Required: true}}, DataDependencies: []string{"daily_price"}},
	}
}
func IsReference(name string) bool { return name == "INDEX_CLOSE" || name == "SECURITY" }

// ReferenceKey permits only static A-share symbols and known index aliases.
func ReferenceKey(call *ast.FunctionCall) (string, error) {
	invalid := fmt.Errorf("AMBIGUOUS_SECURITY: %s", call.Name)
	if len(call.Args) == 0 {
		return "", invalid
	}
	literal, ok := call.Args[0].(*ast.StringLiteral)
	if !ok {
		return "", invalid
	}
	id := strings.ToUpper(literal.Value)
	code, exchange, _ := strings.Cut(id, ".")
	if len(code) != 6 || strings.Trim(code, "0123456789") != "" {
		return "", invalid
	}
	if call.Name == "INDEX_CLOSE" {
		if len(call.Args) != 1 {
			return "", invalid
		}
		if len(id) == 6 {
			switch id {
			case "000300", "000905", "000852", "000001":
				exchange = "SH"
			default:
				return "", invalid
			}
		}
		if exchange != "SH" && exchange != "SZ" {
			return "", invalid
		}
		return "index:" + code + "." + exchange, nil
	}
	if call.Name != "SECURITY" || len(call.Args) != 2 {
		return "", invalid
	}
	field, ok := call.Args[1].(*ast.Identifier)
	if !ok || !strings.EqualFold(field.Name, "CLOSE") {
		return "", invalid
	}
	if exchange != "SH" && exchange != "SZ" && exchange != "BJ" {
		return "", invalid
	}
	return "equity:" + id, nil
}
