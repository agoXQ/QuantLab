package function

// FormulaExample is a curated formula snippet surfaced to editors, docs, and
// AI explanation prompts.
type FormulaExample struct {
	ID          string   `json:"id"`
	Title       string   `json:"title"`
	Category    string   `json:"category"`
	RuleType    string   `json:"rule_type"`
	ReturnType  string   `json:"return_type"`
	Expression  string   `json:"expression"`
	Description string   `json:"description"`
	Tags        []string `json:"tags"`
}

var builtinExamples = []FormulaExample{
	{
		ID:          "signal-golden-cross",
		Title:       "均线金叉信号",
		Category:    CategorySignal,
		RuleType:    "buy_rule",
		ReturnType:  TypeSignal,
		Expression:  "CROSS(MA(CLOSE, 5), MA(CLOSE, 20))",
		Description: "短均线上穿长均线时产生买入信号。",
		Tags:        []string{"信号", "均线", "买入"},
	},
	{
		ID:          "risk-breakdown",
		Title:       "跌破趋势止损",
		Category:    CategorySignal,
		RuleType:    "sell_rule",
		ReturnType:  TypeSignal,
		Expression:  "CROSSDOWN(CLOSE, MA(CLOSE, 20))",
		Description: "收盘价跌破 20 日均线时产生卖出或风控信号。",
		Tags:        []string{"信号", "风控", "卖出"},
	},
}

// ListExamples returns a defensive copy of the built-in example catalog.
func ListExamples() []FormulaExample {
	out := make([]FormulaExample, len(builtinExamples))
	for i, item := range builtinExamples {
		out[i] = item
		out[i].Tags = append([]string(nil), item.Tags...)
	}
	return out
}
