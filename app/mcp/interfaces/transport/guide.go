package transport

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"github.com/agoXQ/QuantLab/app/mcp/contracts"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const revision = "2026-12-18.3"
const profile = "tdx_daily_v1"

const strategyExample = `{"target":{"mode":"new"},"draft":{"title":"双均线示例","formula_profile":"tdx_daily_v1","formula_text":"CROSS(MA(CLOSE,5),MA(CLOSE,20))","sell_rule":"CROSS(MA(CLOSE,20),MA(CLOSE,5))","trading_plan":{"version":2,"entry_mode":"direct","buy_steps":[{"ratio":1}],"exit_mode":"clear","position_mode":"equal","max_positions":10}}}`

var topics = map[string]string{
	"syntax":    "日线选股条件示例：CLOSE > MA(CLOSE, 20)。HOLD_DAYS、AVG_COST、PCT_PROFIT 等持仓变量限卖出、仓位和风险规则，成交当天为第一个持仓日。FILTER 需要上市日起的历史状态，缺失时查看 backtest_issues。先区分当日与此前交易日。使用 REF 引用此前的值。用 formula_check 检查完整文本，编译成功不代表历史信号或未来表现。",
	"functions": "使用 formula_functions 查询当前部署的函数。name 精确匹配，query 搜索名称与说明，二者不能同时给出。按 next_cursor 翻页。缺失函数请勿用相近名称替换。",
	"examples":  "收盘价高于此前 60 日最高价：CLOSE > REF(HHV(HIGH,60),1)。等于前高不符合。至少需要此前 60 日历史。此例不等同于上穿事件，不代表已执行选股。",
	"strategy":  "先用 capabilities 查授权和 profile，调用 formula_check 校验选股、卖出表达式。strategy_preview 参数示例见下方。仅 valid=true 时可用原 draft、target、返回的 digest 和新的 UUID operation_id 请求 strategy_save。逐次确认，拒绝即停止，受理后按原 operation_id 查 operation_get。\n" + strategyExample,
	"execution": "回测需绑定确定的策略及版本。backtest_preview 使用字符串 strategy_id、version_id 以及 YYYY-MM-DD 的 start、end，可用 options.initial_capital 设置本金（元，最多两位小数，默认 100 万），可选 commission_rate（正数）、min_commission（元，最多两位小数）、slippage_rate 和固定卖出 stamp_duty_rate。stamp_duty_mode=historical 按成交日计税，区间限 2020-01-01 至 2026-12-16，不能同时指定固定税率。费率按小数填写，最多六位。提交前核对 capital、config 和 sources。可用 options.universe 明确指定六位股票代码数组，两次比较须使用相同样本。V2 禁止覆盖执行和调仓参数。options.data_quality_mode 默认 strict，research 会剔除不完整证券，提交前核对 excluded_symbols 和 quality_warning。收到 PREFLIGHT_PENDING 时保留原参数，在 options.preflight_id 中传回 preflight_id，每两秒轮询。预检计算最长 150 秒，完成后最多保留两分钟，结果仅领取一次。重启或过期后移除轮询编号重新预检。仅 can_submit 为真时提交 preview_id、digest、新 UUID operation_id。通过 operation_get 查 job_id，再用 backtest_status 确认 report_ready。缺失行情见 coverage.examples（最多八条）。预检受阻可在 MCP 调用记录中核对原因，未提交不产生任务。比较时 expected_changes 列出全部改变的规则。核对信号日、实际成交日和执行规则，委托不等于成交。任务创建不等于已排队。仅终态成功且报告就绪后引用最终指标。",
	"fees":      "使用回测实际成交与费用配置，分别核对手续费、税费和滑点。缺少配置时标未知，不能推断为零。不同费用口径的结果不可直接归因于规则变化。",
	"metrics":   "回撤按净值相对运行峰值的损失幅度展示。区间统计须有该区间完整证据。年化收益 18% 降至 15% 相差负 3 个百分点。缺失值与零分开，不以全程数据替代年度值。",
}

type object = map[string]any

func result(data object) *mcp.CallToolResult {
	b, err := json.Marshal(data)
	const maxPayload = (512 << 10) - 1024 // allow for JSON-RPC framing and request metadata
	if err == nil && len(b)*2 <= maxPayload {
		out := &mcp.CallToolResult{StructuredContent: data, Content: []mcp.Content{&mcp.TextContent{Text: string(b)}}}
		// The text copy escapes JSON again. A single encoded length misses that expansion.
		if wire, e := json.Marshal(out); e == nil && len(wire) <= maxPayload {
			return out
		}
	}
	detail := object{"error": object{"code": "RESULT_TOO_LARGE", "retryable": false, "next_action": "narrow_query"}}
	msg, _ := json.Marshal(detail)
	return &mcp.CallToolResult{IsError: true, StructuredContent: detail, Content: []mcp.Content{&mcp.TextContent{Text: string(msg)}}}
}
func failure(id, code string, after int) *mcp.CallToolResult {
	detail := object{"code": code, "retryable": after > 0, "retry_after_ms": after, "next_action": "correct_input"}
	switch code {
	case "RESULT_TOO_LARGE":
		detail["next_action"] = "narrow_query"
	case "NOT_FOUND":
		detail["next_action"] = "verify_object_reference"
	case "PERMISSION_REQUIRED":
		detail["next_action"] = "request_minimum_scope"
	case "BASE_CHANGED":
		detail["next_action"] = "refresh_and_preview"
	case "QUOTA_EXCEEDED":
		detail["next_action"] = "review_remaining_budget"
	case "PREFLIGHT_EXPIRED":
		detail["next_action"] = "remove_preflight_id_and_preview_again"
	case "PREVIEW_EXPIRED_OR_USED":
		detail["next_action"] = "check_existing_operation_then_preview"
	case "PROFILE_RETIRED":
		detail["next_action"] = "review_migration"
	}
	if after > 0 {
		detail["next_action"] = "retry_after_delay"
	}
	r := result(object{"error": detail})
	if id != "" {
		r.Meta = mcp.Meta{"request_id": id}
	}
	r.IsError = true
	return r
}
func doc(topic string) object {
	body := topics[topic]
	return object{"topic": topic, "profile": profile, "revision": revision, "source": "quantlab://docs/" + profile + "/" + revision + "/" + topic, "text": body, "digest": fmt.Sprintf("sha256:%x", sha256.Sum256([]byte(body)))}
}
func register(s *mcp.Server, c contracts.Catalog, name, description string, fn func(context.Context, object) *mcp.CallToolResult) {
	schema := c.Tools[name].Input()
	validator, err := schema.Resolve(nil)
	if err != nil {
		panic(err)
	}
	s.AddTool(&mcp.Tool{Name: name, Description: description, InputSchema: schema}, func(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		var in object
		if json.Unmarshal(req.Params.Arguments, &in) != nil || validator.Validate(in) != nil {
			return failure("", "INVALID_INPUT", 0), nil
		}
		// Keep the original decimal token: float64 validation alone can round away fractional fen.
		if name == "backtest_batch_preview" {
			var w struct {
				Previews []struct{ Options json.RawMessage }
			}
			if json.Unmarshal(req.Params.Arguments, &w) != nil {
				return failure("", "INVALID_INPUT", 0), nil
			}
			for i, v := range w.Previews {
				if v.Options != nil {
					in["previews"].([]any)[i].(object)["options"] = v.Options
				}
			}
		}
		if name == "backtest_preview" && in["options"] != nil {
			var wire map[string]json.RawMessage
			if json.Unmarshal(req.Params.Arguments, &wire) != nil {
				return failure("", "INVALID_INPUT", 0), nil
			}
			in["options"] = wire["options"]
		}
		if schema.Properties["profile"] != nil && in["profile"] != profile {
			if in["profile"] == "quantlab_v1" {
				return failure("", "PROFILE_RETIRED", 0), nil
			}
			return failure("", "PROFILE_UNAVAILABLE", 0), nil
		}
		if name == "strategy_save" {
			ctx = context.WithValue(ctx, dialogKey{}, req.Session)
		}
		return fn(ctx, in), nil
	})
}
func addGuide(s *mcp.Server, c contracts.Catalog) {
	for topic := range topics {
		data := doc(topic)
		uri := data["source"].(string)
		b, _ := json.Marshal(data)
		s.AddResource(&mcp.Resource{URI: uri, Name: topic, MIMEType: "application/json"}, func(context.Context, *mcp.ReadResourceRequest) (*mcp.ReadResourceResult, error) {
			return &mcp.ReadResourceResult{Contents: []*mcp.ResourceContents{{URI: uri, MIMEType: "application/json", Text: string(b)}}}, nil
		})
	}
	register(s, c, "research_guide", "profile 使用 capabilities.profiles 中的 tdx_daily_v1。strategy 提供完整 V2 草稿示例。topic 支持 syntax、functions、examples、strategy、execution、fees、metrics。", func(_ context.Context, in object) *mcp.CallToolResult {
		topic := in["topic"].(string)
		if _, ok := topics[topic]; !ok || in["revision"] != nil && in["revision"] != revision {
			return failure("", "DOCUMENT_UNAVAILABLE", 0)
		}
		return result(doc(topic))
	})
}
