package function

func SectionFunctions() []FunctionDefinition {
	var out []FunctionDefinition
	for _, name := range []string{"RANK", "PERCENT_RANK", "INDUSTRY_RANK", "INDUSTRY_AVG", "UNIVERSE_AVG", "ADVANCE_RATIO", "LIMIT_UP_COUNT"} {
		d := FunctionDefinition{Name: name, Category: CategoryMath, ReturnType: TypeNumber, Description: "按决策日可见的有效证券样本计算，空样本无信号。", DataDependencies: []string{"daily_price", "as_of_universe"}}
		if name != "ADVANCE_RATIO" && name != "LIMIT_UP_COUNT" {
			d.Args = []ArgDef{{Name: "x", ArgType: "Numeric", Required: true}}
		}
		out = append(out, d)
	}
	return out
}
func IsSection(name string) bool {
	switch name {
	case "RANK", "PERCENT_RANK", "INDUSTRY_RANK", "INDUSTRY_AVG", "UNIVERSE_AVG", "ADVANCE_RATIO", "LIMIT_UP_COUNT":
		return true
	}
	return false
}
