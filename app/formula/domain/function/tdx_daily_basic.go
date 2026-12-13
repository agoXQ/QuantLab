package function

// TDXDailyBasic lists the daily, pointwise functions exposed by the compatible
// profile. Numeric parameters accept either scalars or numeric series.
func TDXDailyBasic() []FunctionDefinition {
	defs := []FunctionDefinition{
		{Name: "AMO", Category: CategoryMarketData, ReturnType: TypeSeries, Description: "成交额（元），与 AMOUNT 同义。", DataDependencies: []string{"daily_price"}},
		{Name: "DATE", Category: CategoryMarketData, ReturnType: TypeSeries, Description: "交易日编码：(年份 - 1900) × 10000 + 月 × 100 + 日。", DataDependencies: []string{"daily_price"}},
	}
	numeric := []struct {
		name, description string
		args              []string
	}{
		{"REVERSE", "返回 X 的相反数。", []string{"x"}},
		{"RANGE", "当 low < X < high 时返回 1，否则返回 0。", []string{"x", "low", "high"}},
		{"BETWEEN", "当 X 落在两个端点之间（含端点）时返回 1，否则返回 0。", []string{"x", "a", "b"}},
		{"MAX6", "返回六个参数的最大值。", []string{"a", "b", "c", "d", "e", "f"}},
		{"MIN6", "返回六个参数的最小值。", []string{"a", "b", "c", "d", "e", "f"}},
		{"ACOS", "反余弦（弧度）。", []string{"x"}},
		{"ASIN", "反正弦（弧度）。", []string{"x"}},
		{"ATAN", "反正切（弧度）。", []string{"x"}},
		{"COS", "余弦，参数使用弧度。", []string{"x"}},
		{"SIN", "正弦，参数使用弧度。", []string{"x"}},
		{"TAN", "正切，参数使用弧度。", []string{"x"}},
		{"EXP", "以自然常数 e 为底的幂。", []string{"x"}},
		{"LN", "自然对数。", []string{"x"}},
		{"LOG", "以 10 为底的对数。", []string{"x"}},
		{"SQRT", "非负数的平方根。", []string{"x"}},
		{"POW", "以 X 为底、Y 为指数的幂。", []string{"x", "y"}},
		{"CEILING", "向上取整。", []string{"x"}},
		{"FLOOR", "向下取整。", []string{"x"}},
		{"INTPART", "向零取整。", []string{"x"}},
		{"FRACPART", "取 X 的有符号小数部分。", []string{"x"}},
		{"ROUND", "四舍五入到整数。", []string{"x"}},
		{"ROUND2", "四舍五入到指定小数位。", []string{"x", "digits"}},
		{"ZTPRICE", "基于输入价格和比例计算理论涨停价（元，保留两位小数）。", []string{"price", "rate"}},
		{"DTPRICE", "基于输入价格和比例计算理论跌停价（元，保留两位小数）。", []string{"price", "rate"}},
	}
	for _, item := range numeric {
		def := FunctionDefinition{
			Name: item.name, Description: item.description, Category: CategoryMath, ReturnType: TypeSeries,
			Args: make([]ArgDef, len(item.args)),
		}
		for i, name := range item.args {
			def.Args[i] = ArgDef{Name: name, ArgType: "Numeric", Required: true}
		}
		defs = append(defs, def)
	}
	return defs
}

var tdxDailyBasicNames = func() map[string]bool {
	names := make(map[string]bool)
	for _, def := range TDXDailyBasic() {
		names[def.Name] = true
	}
	return names
}()

func IsTDXDailyBasic(canonicalName string) bool { return tdxDailyBasicNames[canonicalName] }
