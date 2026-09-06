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
		ID:          "tf-any-5m-trend",
		Title:       "日线内 5m 趋势确认",
		Category:    CategoryTimeframe,
		RuleType:    "stock_select",
		ReturnType:  TypeBoolean,
		Expression:  `ANY_TF("5m", CLOSE > MA(CLOSE, 20))`,
		Description: "日线策略里，只要当日任意 5m 子K站上 20 周期均线即触发。",
		Tags:        []string{"多周期", "5m", "趋势"},
	},
	{
		ID:          "tf-every-30m-bullish",
		Title:       "当日 30m 全部收阳",
		Category:    CategoryTimeframe,
		RuleType:    "buy_rule",
		ReturnType:  TypeBoolean,
		Expression:  `EVERY_TF("30m", CLOSE >= OPEN)`,
		Description: "当日所有 30m 子K收盘价不低于开盘价，用于过滤弱势日内结构。",
		Tags:        []string{"多周期", "30m", "买入"},
	},
	{
		ID:          "tf-last-60m-rsi",
		Title:       "最新 60m RSI 强势过滤",
		Category:    CategoryTimeframe,
		RuleType:    "stock_select",
		ReturnType:  TypeBoolean,
		Expression:  `LAST_TF("60m", RSI(CLOSE, 14)) > 60`,
		Description: "取最新 60m RSI 作为日线筛选的精细过滤条件。",
		Tags:        []string{"多周期", "60m", "RSI"},
	},
	{
		ID:          "value-quality",
		Title:       "高 ROE 低估值",
		Category:    CategoryFinancial,
		RuleType:    "stock_select",
		ReturnType:  TypeBoolean,
		Expression:  "ROE > 15 AND PE < 20",
		Description: "用盈利质量和估值组合做基础选股。",
		Tags:        []string{"财务", "估值", "选股"},
	},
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
