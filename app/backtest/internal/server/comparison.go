package server

import (
	"context"
	job "github.com/agoXQ/QuantLab/app/backtest/domain/backtestjob"
	"github.com/agoXQ/QuantLab/app/backtest/pb"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"strconv"
	"strings"
)

func explainComparison(data fields, level string, reasons []string, base, candidate int64) {
	if level == "full" {
		return
	}
	fixes := map[string]string{}
	for _, reason := range reasons {
		advice := "核对该参数并以相同设置重新预检"
		switch strings.TrimPrefix(reason, "config:") {
		case "unexpected_changes":
			advice = "核对实际规则变化，仅声明实验预先允许的变量"
		case "lookback_bars", "warmup_start":
			advice = "在同一批次按最大历史需求统一预热"
		case "coverage_digest", "opening_limits", "comparison_proof_v1", "index_digest", "historical_evidence", "data_quality":
			advice = "重新冻结同一交易区间的行情、限价、指数和证券样本"
		case "commission_rate", "min_commission", "stamp_duty_rate", "slippage_rate":
			advice = "统一交易费用及滑点设置"
		case "start", "end":
			advice = "统一起止日期和交易日历"
		}
		if strings.HasPrefix(reason, "missing_evidence:") {
			advice = "补齐原始证据或在同一引擎重新预检"
		}
		fixes[reason] = advice
	}
	data["remediation"] = fixes
	data["repreview"] = fields{"tool": "backtest_batch_preview", "source_job_ids": []string{strconv.FormatInt(base, 10), strconv.FormatInt(candidate, 10)}, "requires_confirmation": true}
}

// Never waive an aggregate difference unless the independent trading-period
// projection agrees and a warmup difference actually exists.
func comparisonLevel(a, b *evidence, reasons []string) string {
	c, d := a.j.Config, b.j.Config
	if c.ComparisonProof != d.ComparisonProof {
		return "incomparable"
	}
	if len(reasons) == 0 {
		return "full"
	}
	if c.ComparisonProof == "" || c.LookbackBars == d.LookbackBars && c.WarmupStart == d.WarmupStart {
		return "incomparable"
	}
	for _, r := range reasons {
		switch r {
		case "config:coverage_digest", "config:index_digest", "config:warmup_start", "config:lookback_bars", "config:historical_evidence", "config:data_quality", "config:verified_halt_days":
		default:
			return "incomparable"
		}
	}
	return "conditional"
}

func since[T any](values map[string]map[string]T, start string) map[string]map[string]T {
	out := map[string]map[string]T{}
	for k, m := range values {
		for day, v := range m {
			if day >= start {
				if out[k] == nil {
					out[k] = map[string]T{}
				}
				out[k][day] = v
			}
		}
	}
	return out
}
func comparisonProof(j *job.BacktestJob, market, start string) string {
	c := j.Config
	parts := []any{market, j.Universe, c.Sample}
	if s := c.Sessions; s != nil {
		parts = append(parts, s.Listing, s.Delisting, s.Opening, since(s.Halts, start))
		if s.History != nil {
			parts = append(parts, s.History.SHA)
		}
		if s.Retired != nil {
			parts = append(parts, s.Retired.SHA, s.Retired.Policy)
		}
	}
	if r := c.ReplayData; r != nil {
		if x := r.Extended; x != nil && x.AccountMode != "" {
			parts = append(parts, x.AccountMode, x.Owner, x.Grant)
		}
		parts = append(parts, since(r.References, start), since(r.Factors, start), since(r.Exclusions, start), since(r.IndexEvidence, start), r.HistoryStart)
		for _, p := range r.Disclosures {
			if p.Decision >= start {
				parts = append(parts, p)
			}
		}
	}
	return fingerprint(parts)
}

// WebComparison uses the authenticated gateway identity and returns only the
// comparison projection, never raw research summaries or private inputs.
func (s *BacktestServiceServer) WebComparison(ctx context.Context, q *pb.ComparisonQuery) (*pb.EvidenceResult, error) {
	ids := metadata.ValueFromIncomingContext(ctx, "x-user-id")
	if len(ids) != 1 {
		return nil, status.Error(codes.Unauthenticated, "login required")
	}
	owner, e := strconv.ParseInt(ids[0], 10, 64)
	if e != nil || owner <= 0 {
		return nil, status.Error(codes.Unauthenticated, "login required")
	}
	if q.Baseline == q.Candidate || len(q.ExpectedChanges) > 9 {
		return nil, status.Error(codes.InvalidArgument, "invalid comparison")
	}
	a, ca := s.loadEvidence(ctx, owner, q.Baseline)
	b, cb := s.loadEvidence(ctx, owner, q.Candidate)
	if ca != "" || cb != "" {
		return nil, status.Error(codes.NotFound, "report unavailable")
	}
	for _, key := range q.ExpectedChanges {
		if _, ok := rules(a.j)[key]; !ok {
			return nil, status.Error(codes.InvalidArgument, "invalid rule")
		}
	}
	reasons, changed := compareInputs(a, b, append([]string{}, q.ExpectedChanges...))
	level := comparisonLevel(a, b, reasons)
	if a.j.Config.ComparisonProof != b.j.Config.ComparisonProof {
		reasons = append(reasons, "config:comparison_proof_v1")
	}
	data := fields{"level": level, "reasons": reasons, "changed": changed}
	explainComparison(data, level, reasons, q.Baseline, q.Candidate)
	if level == "full" {
		data["delta_pp"] = (b.report.TotalReturn - a.report.TotalReturn) * 100
	}
	return response(data)
}
