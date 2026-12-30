package function

func TDXDailyState() []FunctionDefinition {
	type entry struct {
		name, description, category, output string
		args                                []string
	}
	entries := []entry{
		{"UPDOWN", "与上一根比较，返回 -1、0 或 1。", CategoryTimeSeries, TypeSeries, []string{"x"}},
		{"UPNDAY", "X 连续 N 根上涨。", CategoryLogical, TypeBoolean, []string{"x", "n"}},
		{"DOWNNDAY", "X 连续 N 根下跌。", CategoryLogical, TypeBoolean, []string{"x", "n"}},
		{"NDAY", "连续 N 根满足 X 大于 Y。", CategoryLogical, TypeBoolean, []string{"x", "y", "n"}},
		{"EXISTR", "历史区间内至少有一根满足条件。", CategoryLogical, TypeBoolean, []string{"condition", "older", "newer"}},
		{"LAST", "历史区间内每一根都满足条件。", CategoryLogical, TypeBoolean, []string{"condition", "older", "newer"}},
		{"ISVALID", "输入是有效有限数值时返回 1。", CategoryLogical, TypeBoolean, []string{"x"}},
		{"IFN", "条件为零时取 A，否则取 B。", CategoryLogical, TypeSeries, []string{"condition", "a", "b"}},
		{"VALUEWHEN", "条件成立时取当前值，其后沿用最近一次触发时的值。", CategoryLogical, TypeSeries, []string{"condition", "x"}},
		{"TMA", "递推 A×上一值＋B×当前值，首值为 X。", CategoryTechnical, TypeSeries, []string{"x", "a", "b"}},
		{"MEMA", "以首个有效值为种子的 1/N 递推均线。", CategoryTechnical, TypeSeries, []string{"x", "n"}},
		{"EXPMA", "以首个有效值为种子的指数均线，权重为 2/(N+1)。", CategoryTechnical, TypeSeries, []string{"x", "n"}},
		{"EXPMEMA", "以首个 N 根连续有效值的均值初始化指数均线。", CategoryTechnical, TypeSeries, []string{"x", "n"}},
		{"DMA", "按当前系数加权当前值与上一递推值。", CategoryTechnical, TypeSeries, []string{"x", "a"}},
		{"AMA", "按当前自适应系数递推平滑。", CategoryTechnical, TypeSeries, []string{"x", "a"}},
		{"SAR", "按日线最高、最低价计算抛物转向值，步长与上限用百分数。", CategoryTechnical, TypeSeries, []string{"n", "step", "limit"}},
		{"SARTURN", "上转返回 1，下转返回 -1，其余返回 0。", CategoryTechnical, TypeSeries, []string{"n", "step", "limit"}},
		{"TFILTER", "过滤重复多头信号，返回 0、买入 1、卖出 2。", CategorySignal, TypeSeries, []string{"buy", "sell", "mode"}},
		{"TTFILTER", "按多空开平状态过滤，返回 0 或买开、卖平、卖开、买平对应的 1–4。", CategorySignal, TypeSeries, []string{"buy_open", "sell_close", "sell_open", "buy_close", "mode"}},
	}
	defs := make([]FunctionDefinition, 0, len(entries))
	for _, item := range entries {
		def := FunctionDefinition{
			Name: item.name, Description: item.description, Category: item.category, ReturnType: item.output,
			Args: make([]ArgDef, len(item.args)),
		}
		for i, name := range item.args {
			def.Args[i] = ArgDef{Name: name, ArgType: "Numeric", Required: true}
			switch {
			case name == "condition" || (item.category == CategorySignal && name != "mode"):
				def.Args[i].ArgType = "Condition"
			case name == "mode" || item.name == "SAR" || item.name == "SARTURN" ||
				(name == "n" && (item.name == "UPNDAY" || item.name == "DOWNNDAY" || item.name == "EXPMEMA")):
				def.Args[i].ArgType = TypeNumber
			}
		}
		if item.name == "SAR" || item.name == "SARTURN" {
			def.DataDependencies = []string{"daily_price"}
		}
		defs = append(defs, def)
	}
	return defs
}

var tdxDailyStateNames = func() map[string]string {
	names := make(map[string]string)
	for _, def := range TDXDailyState() {
		names[def.Name] = def.ReturnType
	}
	return names
}()

func TDXDailyStateType(name string) (string, bool) {
	out, ok := tdxDailyStateNames[name]
	return out, ok
}

func TDXStateRequiresHistory(name string) bool {
	switch name {
	case "EXISTR", "LAST", "VALUEWHEN", "EMA", "EXPMA", "EXPMEMA", "MEMA",
		"TMA", "DMA", "AMA", "SAR", "SARTURN", "FILTER", "TFILTER", "TTFILTER":
		return true
	}
	return false
}

// ReplayHistory identifies calls that need a verified prefix in daily backtests.
func ReplayHistory(name string) bool {
	switch name {
	case "AMA", "ATR", "DMA", "EMA", "EXPMA", "EXPMEMA", "MACD", "MACD_DEA", "MACD_DIF", "MACD_HIST", "MEMA", "RSI", "SAR", "SARTURN", "SMA", "TMA",
		"BARSLAST", "BARSLASTCOUNT", "BARSLASTS", "BARSSINCE", "FILTER", "LOWRANGE", "SUMBARS", "SUMBARSX", "TFILTER", "TOPRANGE", "TTFILTER", "VALUEWHEN":
		return true
	}
	return false
}
