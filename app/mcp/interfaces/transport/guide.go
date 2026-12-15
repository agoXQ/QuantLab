package transport

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"github.com/agoXQ/QuantLab/app/mcp/contracts"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const revision = "2026-12-15.1"
const profile = "tdx_daily_v1"

var topics = map[string]string{
	"syntax":    "日线选股条件示例：CLOSE > MA(CLOSE, 20)。先区分当日与此前交易日。使用 REF 引用此前的值。用 formula_check 检查完整文本，编译成功不代表历史信号或未来表现。",
	"functions": "使用 formula_functions 查询当前部署的函数。name 精确匹配，query 搜索名称与说明，二者不能同时给出。按 next_cursor 翻页。缺失函数请勿用相近名称替换。",
	"examples":  "收盘价高于此前 60 日最高价：CLOSE > REF(HHV(HIGH,60),1)。等于前高不符合。至少需要此前 60 日历史。此例不等同于上穿事件，不代表已执行选股。",
	"strategy":  "按选股、排序、买入、卖出、仓位、调仓、风险核对。区分默认值和未指定参数。交易计划 V2 与外部调仓或执行模式覆盖参数不兼容。保留原策略当前版本时应另建副本。",
	"execution": "回测需绑定确定的策略及版本。核对信号日、实际成交日和执行规则，委托不等于成交。任务创建不等于已排队。仅终态成功且报告就绪后引用最终指标。",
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
	register(s, c, "research_guide", "读取指定环境的资料。topic 支持 syntax、functions、examples、strategy、execution、fees、metrics。", func(_ context.Context, in object) *mcp.CallToolResult {
		topic := in["topic"].(string)
		if _, ok := topics[topic]; !ok || in["revision"] != nil && in["revision"] != revision {
			return failure("", "DOCUMENT_UNAVAILABLE", 0)
		}
		return result(doc(topic))
	})
}
