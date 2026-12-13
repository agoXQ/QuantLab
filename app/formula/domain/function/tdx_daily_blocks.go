package function

import (
	"fmt"
	"strings"

	"github.com/agoXQ/QuantLab/app/formula/domain/ast"
)

func TDXDailyBlocks() []FunctionDefinition {
	var defs []FunctionDefinition
	add := func(name, result, description string, datasets []string, args ...ArgDef) {
		defs = append(defs, FunctionDefinition{Name: name, Category: CategoryMarketData,
			ReturnType: result, Description: description, DataDependencies: datasets, Args: args})
	}
	tdx := []string{"tdx_index", "tdx_member"}
	sw := []string{"index_member_all"}
	index := []string{"index_weight"}
	name := ArgDef{Name: "block", ArgType: TypeString, Required: true}
	ordinal := ArgDef{Name: "ordinal", ArgType: TypeNumber, Required: true}
	add("HYBLOCK", TypeStringSeries, "当日所属通达信行业。", tdx)
	add("DYBLOCK", TypeStringSeries, "当日所属地区。", tdx)
	add("MOREHYBLOCK", TypeStringSeries, "当日申万三级行业名称。", sw)
	add("LEVEL1HYBLOCK", TypeStringSeries, "当日申万一级行业名称。", sw)
	add("HYZSCODE", TypeStringSeries, "当日通达信行业指数代码。", tdx)
	add("GNBLOCK", TypeStringSeries, "当日所属概念名称，按板块代码排序，以逗号分隔。", tdx)
	add("FGBLOCK", TypeStringSeries, "当日所属风格名称，按板块代码排序，以逗号分隔。", tdx)
	add("ZSBLOCK", TypeStringSeries, "有完整成分证据的受维护指数名称。", index)
	add("GNBLOCKNUM", TypeSeries, "当日所属概念数量。", tdx)
	add("FGBLOCKNUM", TypeSeries, "当日所属风格数量。", tdx)
	add("ZSBLOCKNUM", TypeSeries, "当日所属受维护指数数量。", index)
	add("GNBKZSCODE", TypeStringSeries, "当日第 N 个概念指数代码，N 为 1–60。", tdx, ordinal)
	add("FGBKZSCODE", TypeStringSeries, "当日第 N 个风格指数代码，N 为 1–60。", tdx, ordinal)
	members := []string{"tdx_index", "tdx_member", "index_member_all", "index_weight", "stock_basic"}
	add("INBLOCK", TypeBoolean, "按当日完整成分判定归属，支持 GN.、HY. 或 MY. 限定板块名称，MY. 查询调用账户的自定义板块。", members, name)
	add("BLOCKSETNUM", TypeSeries, "按当日完整成分返回指定板块数量，MY. 限定调用账户的自定义板块。", members, name)
	width := []string{"tdx_daily", "daily", "index_weight"}
	add("ADVANCE", TypeSeries, "指定指数或通达信板块日线上涨家数。", width)
	add("DECLINE", TypeSeries, "指定指数或通达信板块日线下跌家数。", width)
	valuation := []string{"tdx_index", "tdx_member", "tdx_daily", "sw_daily"}
	add("HYSYL", TypeSeries, "通达信行业或指数来源的盘后市盈率。", valuation)
	add("HYSJL", TypeSeries, "通达信行业或指数来源的盘后市净率。", valuation)
	add("INDEXA", TypeSeries, "对应大盘日线成交额（元）。深市和创业板使用对应综合指数成交额。", []string{"index_daily", "index_daily_major"})
	add("INDEXADV", TypeSeries, "对应大盘指数的上涨家数。", width)
	add("MAINZSHQ", TypeSeries, "日线 M=0 所属、1 沪、2 深、3 创业板、4 科创50、5 北证50。N=0 收盘、1 昨收、2 开盘、3 最高、4 最低。其余编号待对账。", []string{"index_daily", "index_daily_major"},
		ArgDef{Name: "market", ArgType: TypeNumber, Required: true}, ArgDef{Name: "field", ArgType: TypeNumber, Required: true})
	add("TOTALHQINFO", TypeSeries, "沪深京 A 股盘后。1 上涨、2 下跌、3 收盘涨停、4 收盘跌停、5 上个交易日上涨、6 成交金额（亿元）。", []string{"daily", "stk_limit", "trade_cal"}, ordinal)
	return defs
}

var tdxBlocks = func() map[string]FunctionDefinition {
	out := make(map[string]FunctionDefinition)
	for _, d := range TDXDailyBlocks() {
		out[d.Name] = d
	}
	return out
}()

func TDXBlock(name string) (FunctionDefinition, bool) {
	def, ok := tdxBlocks[strings.ToUpper(name)]
	return def, ok
}

func ValidateTDXBlock(call *ast.FunctionCall) error {
	def, ok := TDXBlock(call.Name)
	if !ok {
		return nil
	}
	if len(call.Args) != len(def.Args) {
		return fmt.Errorf("需要 %d 个参数", len(def.Args))
	}
	switch call.Name {
	case "MAINZSHQ":
		if !integerLiteralIn(call.Args[0], 0, 5) || !integerLiteralIn(call.Args[1], 0, 4) {
			return fmt.Errorf("盘后支持 M=0–5、N=0–4 的整数常量")
		}
	case "TOTALHQINFO":
		if !integerLiteralIn(call.Args[0], 1, 6) {
			return fmt.Errorf("盘后支持 N=1–6 的整数常量")
		}
	case "GNBKZSCODE", "FGBKZSCODE":
		if !integerLiteralIn(call.Args[0], 1, 60) {
			return fmt.Errorf("需要 1–60 的整数常量")
		}
	}
	return nil
}

func integerLiteralIn(node ast.Node, low, high int) bool {
	n, ok := node.(*ast.NumberLiteral)
	return ok && n.Value >= float64(low) && n.Value <= float64(high) && n.Value == float64(int(n.Value))
}
