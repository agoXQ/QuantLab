package contracts

import "github.com/google/jsonschema-go/jsonschema"

type schema = jsonschema.Schema
type fields = map[string]*schema

func textField(desc string, values ...any) *schema {
	return &schema{Type: "string", Description: desc, Enum: values}
}

func record(desc string, properties fields, required ...string) *schema {
	return &schema{Type: "object", Description: desc, Properties: properties, Required: required, AdditionalProperties: &schema{Not: &schema{}}}
}

func steps(detail string) *schema {
	return &schema{Type: "array", Description: detail, Items: record("交易步骤", fields{
		"ratio":      {Type: "number", Description: "占比，1 表示全部"},
		"expression": textField("触发公式"),
		"label":      textField("步骤名称"),
	}, "ratio")}
}

func planSchema() *schema {
	return record("交易计划 V2。交易比例使用小数。", fields{
		"version":            {Type: "integer", Enum: []any{2}},
		"entry_mode":         textField("direct 直接入选买入，signal 还需 buy_rule", "direct", "signal"),
		"buy_steps":          steps("1 到 5 步，正比例之和为 1。首步不填 expression，之后每步必填。"),
		"exit_mode":          textField("clear 清仓或 staged 分步退出时填写 sell_rule，external 不填。", "clear", "staged", "external"),
		"trim_steps":         steps("仅 staged 使用，1 到 5 步，每步需要 expression，比例大于 0 小于 1。"),
		"max_positions":      {Type: "integer", Description: "最多持仓数，至少 1"},
		"position_mode":      textField("equal 等权，fixed 需 budget_ratio，formula 需 position_rule", "equal", "fixed", "formula"),
		"budget_ratio":       {Type: "number", Description: "仅固定仓位，取值 (0,1]"},
		"rebalance":          textField("不调仓时省略。启用时设置 period 或 rebalance_rule，二选一。", "", "weight", "rotate"),
		"period":             textField("调仓频率", "", "daily", "weekly", "monthly"),
		"freeze_drawdown":    {Type: "number", Description: "冻结回撤比例，0 到 1"},
		"liquidate_drawdown": {Type: "number", Description: "清仓回撤比例，启用时不小于冻结比例，至多 1"},
	}, "version", "entry_mode", "buy_steps", "exit_mode", "position_mode", "max_positions")
}

func objectiveSchema(primary bool) *schema {
	f := fields{"metric": textField("指标", "annual_return", "total_return", "max_drawdown", "volatility", "win_rate", "sharpe_ratio"),
		"direction": textField("回撤和波动率 lower，其他 higher", "higher", "lower"),
		"min_delta": textField("higher 的最小差值，十进制字符串"),
		"max_delta": textField("lower 的最大差值，十进制字符串")}
	if primary {
		f["constraints"] = &schema{Type: "array", Items: objectiveSchema(false)}
	}
	return record("候选减基准，比例差用百分点，夏普用原值。", f, "metric", "direction")
}

func nested(k string) *schema {
	switch k {
	case "draft":
		// Keep partial drafts previewable so clients can inspect issues and missing sources.
		return record("有效策略需 title、formula_profile、formula_text、trading_plan。可先预览不完整草稿。", fields{
			"title":           textField("私有策略名称"),
			"formula_profile": textField("日线环境 tdx_daily_v1"),
			"formula_text":    textField("选股表达式"),
			"ranking_rule":    textField("排序表达式"),
			"buy_rule":        textField("买入条件"),
			"sell_rule":       textField("卖出条件"),
			"position_rule":   textField("仓位表达式"),
			"rebalance_rule":  textField("调仓表达式"),
			"risk_rule":       textField("风险规则"),
			"trading_plan":    planSchema()})
	case "target":
		return record("new 仅传 mode。copy 和 append 还需三个字符串 ID。append 切换原策略版本。", fields{
			"mode":                textField("保存方式", "new", "copy", "append"),
			"source_strategy_id":  textField("来源策略 ID"),
			"source_version_id":   textField("来源版本 ID"),
			"expected_current_id": textField("预期当前版本 ID")}, "mode")
	case "objective":
		return objectiveSchema(true)
	case "options":
		return record("V2 可指定股票池、本金、费用、滑点及质量模式，可轮询预检，不得覆盖交易计划。", fields{
			"data_quality_mode": textField("默认 strict。research 显式排除行情缺失证券，提交前核对排除项和偏差。", "strict", "research"),
			"retry_of_job_id":   {Type: "string", Pattern: "^[1-9][0-9]{0,18}$", Description: "仅重试本人失败任务，保持原策略、日期、输入和费用，不能同时覆盖运行选项。"},
			"preflight_id":      {Type: "string", Pattern: "^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$", Description: "轮询时填写上次返回的预检编号，其余参数保持原样。"},
			"commission_rate":   {Type: "number", Minimum: ptr(0.000001), Maximum: ptr(1.0), Description: "佣金率，正小数，最多六位小数。"},
			"min_commission":    {Type: "number", Minimum: ptr(0.0), Maximum: ptr(1e12), Description: "单笔最低佣金（元），最多两位小数。"},
			"stamp_duty_rate":   {Type: "number", Minimum: ptr(0.0), Maximum: ptr(1.0), Description: "固定卖出印花税率，最多六位小数。"},
			"stamp_duty_mode":   {Type: "string", Enum: []any{"fixed", "historical"}, Description: "fixed 必须提供 stamp_duty_rate。historical 仅支持 2020-01-01 至 2026-12-16，不得指定固定税率。"},
			"slippage_rate":     {Type: "number", Minimum: ptr(0.0), Maximum: ptr(0.999999), Description: "滑点率，最多六位小数。"},
			"initial_capital":   {Type: "number", Minimum: ptr(0.01), Maximum: ptr(1e12), Description: "初始本金（元），最多两位小数。省略时使用 100 万元。"},
			"universe":          {Type: "array", MinItems: ptr(1), UniqueItems: true, Description: "固定股票池，传入不重复的六位代码。省略则使用平台股票池。研究模式可按历史上市退市区间动态纳入，以预检说明为准。", Items: &schema{Type: "string", Pattern: "^[0-9]{6}$"}},
			"execution_mode":    textField("执行模式 trading 或 rebalance"), "rebalance_period": textField("调仓周期 daily、weekly 或 monthly")})
	case "range":
		return record("完整区间", fields{"start": textField("开始日期 YYYY-MM-DD"), "end": textField("结束日期 YYYY-MM-DD")}, "start", "end")
	}
	panic("unknown nested field: " + k)
}
