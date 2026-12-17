package transport

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"

	"github.com/agoXQ/QuantLab/app/formula/research"
	"github.com/agoXQ/QuantLab/app/strategy/pb"
	"github.com/agoXQ/QuantLab/pkg/tradingplan"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type draft struct {
	Title     string            `json:"title"`
	Profile   string            `json:"formula_profile"`
	Text      string            `json:"formula_text"`
	Ranking   string            `json:"ranking_rule"`
	Buy       string            `json:"buy_rule"`
	Sell      string            `json:"sell_rule"`
	Position  string            `json:"position_rule"`
	Rebalance string            `json:"rebalance_rule"`
	Risk      string            `json:"risk_rule"`
	Plan      *tradingplan.Plan `json:"trading_plan"`
}
type target struct {
	Mode     string `json:"mode"`
	Strategy string `json:"source_strategy_id"`
	Version  string `json:"source_version_id"`
	Current  string `json:"expected_current_id"`
}

func canonical(v any) []byte { b, _ := json.Marshal(v); return b }
func decode(v any, out any) error {
	d := json.NewDecoder(bytes.NewReader(canonical(v)))
	d.DisallowUnknownFields()
	return d.Decode(out)
}
func changes(base, candidate draft) []object {
	var before, after object
	_ = decode(base, &before)
	_ = decode(candidate, &after)
	keys := []string{}
	for k := range after {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	diff := []object{}
	for _, k := range keys {
		if !bytes.Equal(canonical(before[k]), canonical(after[k])) {
			diff = append(diff, object{"field": k, "before": before[k], "after": after[k]})
		}
	}
	return diff
}
func (a Access) preview(ctx context.Context, in object) *mcp.CallToolResult {
	var d draft
	var t target
	if decode(in["draft"], &d) != nil || decode(in["target"], &t) != nil {
		return failure("", "INVALID_INPUT", 0)
	}
	req, problem := previewRequest(d, t, a.allows("strategy:read"))
	if problem != nil {
		return problem
	}
	ctx, cancel := a.rpc(ctx)
	defer cancel()
	r, e := a.Strategy.PreviewVersion(ctx, req)
	if e != nil {
		switch status.Code(e) {
		case codes.InvalidArgument:
			return failure("", "INVALID_TARGET", 0)
		case codes.FailedPrecondition:
			return failure("", "BASE_CHANGED", 0)
		case codes.Unimplemented:
			return failure("", "NOT_ENABLED", 0)
		}
		return lookupFailure(e)
	}
	base := draft{}
	if v := r.Baseline; v != nil {
		base = draft{r.BaselineTitle, v.FormulaProfile, v.FormulaText, v.RankingRule, v.BuyRule, v.SellRule, v.PositionRule, v.RebalanceRule, v.RiskRule, v.TradingPlan}
	}
	data := object{"target": t, "draft": d, "sources": r.Sources, "issues": append([]string{}, r.Issues...), "valid": len(r.Issues) == 0, "diff": changes(base, d), "visibility": "private", "changes_source_pointer": t.Mode == "append", "persisted": false, "rule_revision": revision, "semantics_verified": false}
	research.Analyze(ctx, d.Profile, research.Rules(d.Text, d.Buy, d.Sell, d.Risk, d.Rebalance, d.Position, d.Ranking, d.Plan)).AddTo(data)
	if t.Mode != "new" {
		data["base_title"] = r.BaselineTitle
		data["base_visibility"] = r.BaseVisibility
		data["base_status"] = r.BaseStatus
	}
	if len(r.Issues) == 0 {
		data["digest"] = fmt.Sprintf("sha256:%x", sha256.Sum256(canonical(data)))
	}
	return result(data)
}

func previewRequest(d draft, t target, read bool) (*pb.PreviewVersionRequest, *mcp.CallToolResult) {
	req := &pb.PreviewVersionRequest{Title: d.Title, Mode: t.Mode, Draft: &pb.StrategyVersion{FormulaText: d.Text, FormulaProfile: d.Profile, RankingRule: d.Ranking, BuyRule: d.Buy, SellRule: d.Sell, PositionRule: d.Position, RebalanceRule: d.Rebalance, RiskRule: d.Risk, TradingPlan: d.Plan}}
	if t.Mode == "new" {
		if t.Strategy != "" || t.Version != "" || t.Current != "" {
			return nil, failure("", "INVALID_TARGET", 0)
		}
	} else {
		if !read {
			return nil, failure("", "PERMISSION_REQUIRED", 0)
		}
		for id, raw := range map[*int64]string{&req.SourceStrategyId: t.Strategy, &req.SourceVersionId: t.Version, &req.ExpectedCurrentId: t.Current} {
			n, e := strconv.ParseInt(raw, 10, 64)
			if e != nil || n <= 0 {
				return nil, failure("", "INVALID_TARGET", 0)
			}
			*id = n
		}
	}
	return req, nil
}
