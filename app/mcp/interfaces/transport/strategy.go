package transport

import (
	"context"
	"fmt"
	"strconv"

	common "github.com/agoXQ/QuantLab/api/common/v1"
	"github.com/agoXQ/QuantLab/app/mcp/contracts"
	"github.com/agoXQ/QuantLab/app/mcp/domain/page"
	"github.com/agoXQ/QuantLab/app/strategy/pb"
	"github.com/agoXQ/QuantLab/pkg/formulaprofile"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

func addStrategy(s *mcp.Server, c contracts.Catalog, a Access) {
	register(s, c, "strategy_list", "仅查询本人策略。query 搜索标题与说明。支持 page.cursor 和 page.limit。", a.listStrategies)
	register(s, c, "strategy_get", "仅查询本人指定策略的版本。省略 version_id 时读取当前版本。所有标识均为字符串。", a.getStrategy)
}
func strategySummary(v *pb.Strategy) object {
	var current any
	if v.CurrentVersionId > 0 {
		current = strconv.FormatInt(v.CurrentVersionId, 10)
	}
	return object{"strategy_id": strconv.FormatInt(v.Id, 10), "title": v.Title, "current_version_id": current, "visibility": v.Visibility.String(), "status": v.Status.String(), "can_append": v.Visibility == common.Visibility_PRIVATE && v.Status == common.Status_DRAFT}
}
func lookupFailure(e error) *mcp.CallToolResult {
	switch status.Code(e) {
	case codes.DeadlineExceeded, codes.Unavailable, codes.ResourceExhausted:
		return failure("", "TEMPORARY_UNAVAILABLE", 1000)
	}
	return failure("", "NOT_FOUND", 0)
}
func (a Access) listStrategies(ctx context.Context, in object) *mcp.CallToolResult {
	q, _ := in["query"].(string)
	if len(q) > 256 {
		return failure("", "INVALID_INPUT", 0)
	}
	p, _ := in["page"].(object)
	cursor, _ := p["cursor"].(string)
	limit := 20
	if n, ok := p["limit"].(float64); ok {
		limit = int(n)
	}
	binding := fmt.Sprintf("strategy:%d:%q", a.Owner, q)
	before, e := page.Parse(a.Secret, binding, cursor)
	if e != nil {
		return failure("", "INVALID_CURSOR", 0)
	}
	ctx, cancel := a.rpc(ctx)
	defer cancel()
	ctx = metadata.AppendToOutgoingContext(ctx, "x-ql-owner-view", "1", "x-ql-before-id", fmt.Sprint(before), "x-ql-query-bin", q)
	var header metadata.MD
	list, e := a.Strategy.ListStrategies(ctx, &pb.ListStrategiesRequest{AuthorId: a.Owner, Limit: int32(limit + 1)}, grpc.Header(&header))
	if e != nil || len(header.Get("x-ql-owner-view")) == 0 {
		return failure("", "TEMPORARY_UNAVAILABLE", 1000)
	}
	items := []object{}
	last := before
	next := ""
	for _, st := range list.Strategies {
		if st.GetAuthorId() != a.Owner || st.Id <= 0 || last != 0 && st.Id >= last {
			return failure("", "INVALID_RESULT", 0)
		}
		if len(items) == limit {
			next = page.Sign(a.Secret, binding, last)
			break
		}
		items = append(items, strategySummary(st))
		last = st.Id
	}
	return result(object{"items": items, "count": len(items), "has_more": next != "", "next_cursor": next, "truncated": false})
}
func versionProfile(raw string) string { return string(formulaprofile.StoredSource(raw)) }
func (a Access) getStrategy(ctx context.Context, in object) *mcp.CallToolResult {
	id, e := strconv.ParseInt(in["strategy_id"].(string), 10, 64)
	if e != nil || id <= 0 {
		return failure("", "NOT_FOUND", 0)
	}
	ctx, cancel := a.rpc(ctx)
	defer cancel()
	ctx = metadata.AppendToOutgoingContext(ctx, "x-ql-owner-view", "1", "x-ql-strategy-id", fmt.Sprint(id))
	res, e := a.Strategy.GetStrategy(ctx, &pb.GetStrategyRequest{StrategyId: id})
	st := res.GetStrategy()
	if e != nil || st.GetAuthorId() != a.Owner || st.GetId() != id {
		return lookupFailure(e)
	}
	out := strategySummary(st)
	vID := st.CurrentVersionId
	if raw, ok := in["version_id"].(string); ok {
		vID, e = strconv.ParseInt(raw, 10, 64)
		if e != nil || vID <= 0 {
			return failure("", "NOT_FOUND", 0)
		}
	}
	if vID == 0 {
		out["version_id"] = nil
		return result(out)
	}
	resp, e := a.Strategy.GetVersion(ctx, &pb.GetVersionRequest{VersionId: vID})
	v := resp.GetVersion()
	if e != nil || v.GetStrategyId() != id || v.GetId() != vID {
		return lookupFailure(e)
	}
	out["version_id"] = fmt.Sprint(vID)
	out["is_current"] = vID == st.CurrentVersionId
	out["formula_profile"] = versionProfile(v.FormulaProfile)
	out["profile_inferred"] = v.FormulaProfile == ""
	out["rules"] = object{"formula_text": v.FormulaText, "ranking_rule": v.RankingRule, "buy_rule": v.BuyRule, "sell_rule": v.SellRule, "position_rule": v.PositionRule, "rebalance_rule": v.RebalanceRule, "risk_rule": v.RiskRule, "trading_plan": v.TradingPlan}
	return result(out)
}
