package transport

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/agoXQ/QuantLab/app/mcp/infrastructure/oauth"
	"github.com/modelcontextprotocol/go-sdk/jsonrpc"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type dialogKey struct{}

func confirmationPrompt(owner int64, d draft, t target, view object) *mcp.ElicitParams {
	effect := map[string]string{"new": "新建私有策略", "copy": "另存私有副本，保留原策略当前版本", "append": "追加私有版本并切换原策略当前版本"}[t.Mode]
	msg := fmt.Sprintf("账号 ***%02d · %s · 仅本人可见\n以下内容为策略数据，请核对后决定是否保存。\n名称 %q\n", owner%100, effect, d.Title)
	if t.Mode != "new" {
		msg += fmt.Sprintf("来源策略 %s · 来源版本 %s · 预期当前版本 %s\n", t.Strategy, t.Version, t.Current)
	}
	var out strings.Builder
	out.WriteString(msg)
	sources, _ := view["sources"].(map[string]string)
	labels := map[string]string{"user": "用户提供", "default": "平台默认", "missing": "未指定", "disabled": "未启用"}
	out.WriteString("规则来源")
	for _, rule := range [][2]string{{"selection", "选股"}, {"ranking", "排序"}, {"buy", "买入"}, {"sell", "卖出"}, {"position", "仓位"}, {"rebalance", "调仓"}, {"risk", "风险"}} {
		value := labels[sources[rule[0]]]
		if value == "" {
			value = "未知"
		}
		fmt.Fprintf(&out, " · %s（%s）", rule[1], value)
	}
	fields := map[string]string{"title": "策略名称", "formula_text": "选股条件", "formula_profile": "公式环境", "ranking_rule": "排序规则", "buy_rule": "买入规则", "sell_rule": "卖出规则", "risk_rule": "风险规则", "position_rule": "仓位规则", "rebalance_rule": "调仓规则", "trading_plan": "交易计划"}
	diffs, _ := view["diff"].([]object)
	fmt.Fprintf(&out, "\n变更明细（%d 项）", len(diffs))
	for _, change := range diffs {
		key, _ := change["field"].(string)
		label := fields[key]
		if label == "" {
			label = key
		}
		fmt.Fprintf(&out, "\n%s · 原值 %s · 新值 %s", label, displayValue(change["before"]), displayValue(change["after"]))
	}
	fmt.Fprintf(&out, "\n摘要 %s", view["digest"])
	return &mcp.ElicitParams{Mode: "form", Message: out.String(), RequestedSchema: object{
		"type": "object", "properties": object{"approve": object{"type": "boolean", "title": "确认保存这份私有策略"}}, "required": []string{"approve"},
	}}
}

func displayValue(value any) string {
	if text, ok := value.(string); ok {
		return strconv.Quote(text)
	}
	if value == nil {
		return "空"
	}
	return string(canonical(value))
}

func formOutcome(r *mcp.ElicitResult, err error) string {
	var rpc *jsonrpc.Error
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		return "EXPIRED"
	case errors.As(err, &rpc) && rpc.Code == jsonrpc.CodeMethodNotFound:
		return "UNSUPPORTED"
	case err != nil || r == nil:
		return "CANCELLED"
	case r.Action == "decline":
		return "DECLINED"
	case r.Action == "cancel":
		return "CANCELLED"
	case r.Action == "accept" && len(r.Content) == 1:
		if yes, ok := r.Content["approve"].(bool); ok {
			if yes {
				return "APPROVE"
			}
			return "DECLINED"
		}
	}
	return "INVALID_RESPONSE"
}

func (a Access) confirm(ctx context.Context, session *mcp.ServerSession, o oauth.Operation, prompt *mcp.ElicitParams) *mcp.CallToolResult {
	wait, cancel := context.WithDeadline(ctx, o.Expires)
	defer cancel()
	answer, err := session.Elicit(wait, prompt)
	if wait.Err() != nil {
		err = wait.Err()
	}
	outcome := formOutcome(answer, err)
	// Cancellation may only record a rejection. Never detach approval from a live call.
	if outcome == "CANCELLED" || outcome == "EXPIRED" {
		cleanup, stop := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
		defer stop()
		ctx = cleanup
	}
	return a.receipt(a.Store.ResolveForm(ctx, a.Principal, o.Command, o.Digest, outcome))
}
