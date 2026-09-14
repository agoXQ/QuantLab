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
	{ID: "historical-volume-rise", Title: "近期多次上涨放量", Category: CategorySignal, RuleType: "stock_select", ReturnType: "Boolean", Expression: "COUNT(C>O AND V>MA(V,5),10)>=3", Description: "最近 10 根 K 线中，至少 3 根上涨且成交量超过 5 周期均量。", Tags: []string{"历史条件", "成交量"}},
	{ID: "macd-lines-cross", Title: "MACD 双线金叉", Category: CategorySignal, RuleType: "buy_rule", ReturnType: TypeSignal, Expression: "CROSS(MACD_DIF(C,12,26,9), MACD_DEA(C,12,26,9))", Description: "DIF 上穿 DEA；MACD_HIST 返回两者差值的两倍。", Tags: []string{"MACD", "信号"}},
	{ID: "boll-upper-breakout", Title: "突破布林上轨", Category: CategorySignal, RuleType: "buy_rule", ReturnType: TypeSignal, Expression: "CROSS(C, BOLL_UP(C,20,2))", Description: "收盘价上穿布林上轨；上下轨沿用样本标准差。", Tags: []string{"布林带", "突破"}},
	{ID: "atr-volatility", Title: "相对真实波幅", Category: CategoryTechnical, RuleType: "stock_score", ReturnType: TypeSeries, Expression: "ATR(H,L,C,14) / C", Description: "14 周期 Wilder ATR 相对收盘价的比值。", Tags: []string{"ATR", "波动率"}},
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
