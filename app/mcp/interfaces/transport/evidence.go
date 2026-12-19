package transport

import (
	"context"
	"encoding/json"
	bt "github.com/agoXQ/QuantLab/app/backtest/pb"
	"github.com/agoXQ/QuantLab/pkg/privatecommand"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"time"
)

func evidenceResult(r *bt.EvidenceResult, e error) *mcp.CallToolResult {
	if e != nil {
		return lookupFailure(e)
	}
	if r.Reason != "" {
		if r.Reason == "REPORT_PENDING" || r.Reason == "TEMPORARY_UNAVAILABLE" {
			return failure("", r.Reason, 3000)
		}
		return failure("", r.Reason, 0)
	}
	var data object
	if json.Unmarshal([]byte(r.DataJson), &data) != nil {
		return failure("", "INVALID_RESULT", 0)
	}
	return result(data)
}
func (a Access) evidence(ctx context.Context, in object) *mcp.CallToolResult {
	q := &bt.EvidenceQuery{JobId: positive(in["job_id"]), ClientId: a.Principal.Client, Kind: "report", Limit: 20}
	if q.JobId == 0 {
		return failure("", "INVALID_INPUT", 0)
	}
	if v, ok := in["range"]; ok {
		var r struct {
			Start string `json:"start"`
			End   string `json:"end"`
		}
		if decode(v, &r) != nil || r.Start == "" || r.End == "" {
			return failure("", "INVALID_RANGE", 0)
		}
		q.Start = r.Start
		q.End = r.End
	}
	if k, ok := in["kind"].(string); ok {
		if k == "report" {
			return failure("", "INVALID_INPUT", 0)
		}
		q.Kind = k
		q.Symbol, _ = in["symbol"].(string)
		p, _ := in["page"].(object)
		q.Cursor, _ = p["cursor"].(string)
		if n, ok := p["limit"].(float64); ok {
			q.Limit = int32(n)
		}
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	r, e := a.Backtest.QueryEvidence(privatecommand.Sign(ctx, a.Owner, q), q)
	if e == nil && r.GetReason() == "PERMISSION_REQUIRED" && q.Kind != "report" {
		out := result(object{"error": object{"code": r.Reason, "retryable": false, "kind": q.Kind, "next_action": "contact_admin", "required_scope": "backtest:read", "requires_platform_grant": true, "actions": []string{"contact_admin"}}})
		out.IsError = true
		return out
	}
	return evidenceResult(r, e)
}
func (a Access) compare(ctx context.Context, in object) *mcp.CallToolResult {
	q := &bt.ComparisonQuery{Baseline: positive(in["baseline_job_id"]), Candidate: positive(in["candidate_job_id"]), ObjectiveJson: string(canonical(in["objective"]))}
	if q.Baseline == 0 || q.Candidate == 0 || q.Baseline == q.Candidate || decode(in["expected_changes"], &q.ExpectedChanges) != nil {
		return failure("", "INVALID_INPUT", 0)
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	return evidenceResult(a.Backtest.CompareReports(privatecommand.Sign(ctx, a.Owner, q), q))
}
