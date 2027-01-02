package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/agoXQ/QuantLab/app/backtest/internal/svc"
	"github.com/agoXQ/QuantLab/pkg/replaydata"
	"math"
	"reflect"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/agoXQ/QuantLab/app/backtest/domain/analysis"
	job "github.com/agoXQ/QuantLab/app/backtest/domain/backtestjob"
	bterr "github.com/agoXQ/QuantLab/app/backtest/domain/errors"
	"github.com/agoXQ/QuantLab/app/backtest/domain/report"
	"github.com/agoXQ/QuantLab/app/backtest/pb"
)

type fields = map[string]any
type evidence struct {
	j        *job.BacktestJob
	report   *report.PerformanceReport
	engine   string
	complete bool
}

func reason(code string) (*pb.EvidenceResult, error) { return &pb.EvidenceResult{Reason: code}, nil }
func response(v fields) (*pb.EvidenceResult, error) {
	data, e := json.Marshal(v)
	if e != nil {
		return nil, unavailable
	}
	if len(data) > 512<<10 {
		return reason("RESULT_TOO_LARGE")
	}
	return &pb.EvidenceResult{DataJson: string(data)}, nil
}
func (s *BacktestServiceServer) loadEvidence(ctx context.Context, owner, id int64) (*evidence, string) {
	if owner <= 0 || id <= 0 {
		return nil, "NOT_FOUND"
	}
	sc := s.svcCtx
	j, e := sc.BacktestSvc.Get(ctx, id)
	if errors.Is(e, bterr.ErrJobNotFound) || e == nil && (j == nil || j.UserID != owner) {
		return nil, "NOT_FOUND"
	}
	if e != nil {
		return nil, "TEMPORARY_UNAVAILABLE"
	}
	if j.Status != "COMPLETED" {
		if j.Status.IsTerminal() {
			return nil, "REPORT_UNAVAILABLE"
		}
		return nil, "REPORT_PENDING"
	}
	r, e := sc.BacktestSvc.GetReport(ctx, id)
	if errors.Is(e, bterr.ErrReportNotFound) || e == nil && r == nil {
		return nil, "REPORT_UNAVAILABLE"
	}
	if e != nil || r.JobID != id {
		return nil, "TEMPORARY_UNAVAILABLE"
	}
	out := &evidence{j: j, report: r}
	// Preserve unknowns in historical JSON. Unmarshalling alone would turn
	// a missing commission, for instance, into a seemingly valid zero rate.
	e = sc.DB.QueryRowContext(ctx, `SELECT coalesce(d.engine_version,''),(jsonb_typeof(j.config->'evidence_v1')='object' AND j.config ? 'evidence_v1' OR NOT EXISTS (
 SELECT 1 FROM backtest_command_receipt c JOIN backtest_preflight p ON p.command_id=c.command_id
 WHERE c.job_id=j.id AND c.owner_id=j.user_id AND p.delivery=2 AND c.action='backtest_run' AND c.reason=''
 )) AND jsonb_strip_nulls(j.config) ?& ARRAY['commission_rate','slippage_rate','stamp_duty_rate','min_commission','execution_mode','rebalance_frequency','max_position_count','lookback_bars','adjustment','coverage_digest','warmup_start']
 FROM backtest_job j LEFT JOIN backtest_dispatch d ON d.job_id=j.id WHERE j.user_id=$1 AND j.id=$2 AND j.status='COMPLETED'`, owner, id).Scan(&out.engine, &out.complete)
	if e != nil {
		return nil, "TEMPORARY_UNAVAILABLE"
	}
	if !j.Config.EvidenceValid() {
		out.complete = false
	}
	return out, ""
}
func (x *evidence) metrics() map[string]float64 {
	r := x.report
	return map[string]float64{"annual_return": r.AnnualReturn, "total_return": r.TotalReturn, "max_drawdown": math.Abs(r.MaxDrawdown), "volatility": r.Volatility, "sharpe_ratio": r.SharpeRatio, "win_rate": r.WinRate}
}
func (x *evidence) bounds() (string, string) {
	return x.j.Range.Start.Format(time.DateOnly), x.j.Range.End.Format(time.DateOnly)
}
func metric(id int64, key string, value any, start, end, path string) fields {
	state := "available"
	if value == nil {
		state = "unavailable"
	}
	return fields{"key": key, "value": value, "unit": analysis.Unit(key), "direction": analysis.Directions[key], "precision": 6, "start": start, "end": end, "availability": state, "source": fields{"job_id": fmt.Sprint(id), "path": path}}
}
func (x *evidence) summary() fields {
	j := x.j
	c := j.Config
	start, end := x.bounds()
	metrics := fields{}
	for key, v := range x.metrics() {
		metrics[key] = metric(j.ID, key, analysis.Decimal(v), start, end, "report."+key)
	}
	v, y, reason := analysis.Compound(j.Range.Start, j.Range.End, j.InitialCapital, x.report)
	var value any
	if v != nil {
		value = analysis.Decimal(*v)
	}
	growth := metric(j.ID, "cagr", value, start, end, "report.final_asset")
	growth["unit"] = "fraction"
	growth["direction"] = "higher"
	growth["method"] = "calendar_anniversary_v1"
	growth["years"] = y
	growth["short_period"] = y > 0 && y < 1
	if reason != "" {
		growth["reason"] = reason
	}
	metrics["cagr"] = growth
	// Only return execution parameters. Expressions and trading-plan steps
	// remain private even when comparing reports of different versions.
	config := fields{"start": start, "end": end, "initial_capital": j.InitialCapital, "benchmark": j.Benchmark, "profile": j.FormulaProfile, "price_version": j.DataVersion, "pool_size": len(j.Universe), "pool_digest": fingerprint(j.Universe), "daily_snapshot": j.DailySnapshotID, "account_snapshot": j.AccountSnapshotID, "indicator_revision": j.IndicatorRevision}
	discloseAccount(config, c.ReplayData)
	if x.complete && x.engine == engine {
		config["engine"] = x.engine
		p := c.Evidence
		if p == nil {
			p = c.ProjectEvidence()
		}
		summarySessions := &replaydata.Sessions{Opening: p.Opening}
		config["market_data_warnings"] = marketWarnings(summarySessions, c.Adjustment, c.Sample != nil)
		if p.HasSessions {
			if p.Opening != nil {
				config["opening_limits"] = openingFields(p.Opening, p.OpeningDigest, c.BacktestExclusion != nil && len(c.BacktestExclusion.Excluded) > 0)
				if c.Sample != nil && p.Opening.Effective != nil {
					config["effective_opening_limits"] = p.Opening.Effective
				}
			}
			config["verified_halt_days"] = p.HaltCount
			config["listing_boundaries"] = p.ListingCount
		}
		if p.IndexDigest != "" {
			config["index_warning"] = svc.IndexWarning
			if len(p.IndexRanges) > 0 {
				config["index_reconstruction"] = p.IndexRanges
			}
			config["index_digest"] = p.IndexDigest
		}
		if r := c.ReplayData; r != nil && len(r.Disclosures) > 0 {
			config["disclosure_reconstruction"] = disclosureSummary(r.Disclosures)
		}
		if s := c.Sample; s != nil {
			config["data_quality_mode"] = "research"
			config["requested_universe_count"] = s.RequestedCount
			config["requested_universe_digest"] = s.RequestedDigest
			config["excluded_count"] = len(s.Excluded)
			config["excluded_symbols"] = s.Excluded
			config["missing_security_days"] = s.Missing
			config["quality_warning"] = svc.QualityWarning
		}
		discloseExclusions(config, j, nil)
		config["adjustment"] = c.Adjustment
		config["coverage_digest"] = c.CoverageDigest
		config["warmup_start"] = c.WarmupStart
		config["commission_rate"] = c.CommissionRate
		config["slippage_rate"] = c.SlippageRate
		if c.StampDutyMode != "" {
			config["stamp_duty_mode"] = c.StampDutyMode
		}
		if c.StampDutyMode == "historical" {
			config["stamp_duty_version"] = c.StampDutyVersion
		} else {
			config["stamp_duty_rate"] = c.StampDutyRate
		}
		config["min_commission"] = c.MinCommission
		config["execution_mode"] = c.ExecutionMode
		config["rebalance_frequency"] = c.RebalanceFrequency
		config["max_position_count"] = c.MaxPositionCount
		config["lookback_bars"] = c.LookbackBars
		config["plan_version"] = c.TradingPlan.GetVersion()
		config["matching"] = "next_open"
		config["sample_warning"] = "当前上市股票池，存在历史样本偏差"
		if s := p; s.History != nil {
			config["historical_evidence"] = s.History
			if s.Retired != nil && c.Sample != nil {
				config["data_quality"] = s.Retired.Quality(len(j.Universe), c.Sample.RequestedCount)
			}
			config["sample_warning"] = "沪深按事后上市退市区间动态纳入，其他证券沿用数据库边界。缺失样本排除，原价成交，补充因子仅用于核验。"
		}
		config["dependencies"] = fields{"price": "required", "volume": "required", "requires_amount": c.RequiresAmount, "daily_fields": "not_applicable", "account": "not_applicable", "indicators": "not_applicable"}
	} else {
		config["execution_evidence"] = "unknown"
	}
	out := fields{"job_id": fmt.Sprint(j.ID), "strategy_id": fmt.Sprint(j.StrategyID), "version_id": fmt.Sprint(j.VersionID), "config": config, "metrics": metrics, "trade_count": x.report.TradeCount, "scope": "full"}
	if c.SnapshotFormat == 2 && c.SnapshotID != "" {
		out["snapshot_id"] = c.SnapshotID
		out["snapshot_format"] = c.SnapshotFormat
		if c.RetryOfJobID > 0 {
			out["retry_of_job_id"] = fmt.Sprint(c.RetryOfJobID)
		}
	}
	return out
}
func (s *BacktestServiceServer) QueryEvidence(ctx context.Context, q *pb.EvidenceQuery) (*pb.EvidenceResult, error) {
	owner := s.owner(ctx, q)
	x, code := s.loadEvidence(ctx, owner, q.JobId)
	if code != "" {
		return reason(code)
	}
	first, last := x.bounds()
	start, end := q.Start, q.End
	scoped := start != "" || end != ""
	if !scoped {
		start, end = first, last
	}
	if _, e := time.Parse(time.DateOnly, start); e != nil {
		return reason("INVALID_RANGE")
	}
	if _, e := time.Parse(time.DateOnly, end); e != nil || start > end {
		return reason("INVALID_RANGE")
	}
	if q.Kind != "report" {
		return s.details(ctx, x, q, start, end)
	}
	data := x.summary()
	if scoped {
		data["scope"] = "range"
		data["metrics"] = fields{}
		delete(data, "trade_count")
	}
	var days []string
	if start >= first && end <= last && s.svcCtx.MarketDataDB != nil {
		rows, e := s.svcCtx.MarketDataDB.QueryContext(ctx, `SELECT to_char(trade_date,'YYYY-MM-DD'),is_open FROM trading_calendar WHERE trade_date BETWEEN $1 AND $2 ORDER BY trade_date`, start, end)
		if e != nil {
			return nil, unavailable
		}
		defer rows.Close()
		n := 0
		for rows.Next() {
			var d string
			var open bool
			if rows.Scan(&d, &open) != nil {
				return nil, unavailable
			}
			n++
			if open {
				days = append(days, d)
			}
		}
		if rows.Err() != nil {
			return nil, unavailable
		}
		a, _ := time.Parse(time.DateOnly, start)
		b, _ := time.Parse(time.DateOnly, end)
		// Some feeds only store sessions. For those, Window checks every
		// date against the ordered equity curve. Mixed calendars must be dense.
		if n != len(days) && n != int(b.Sub(a).Hours()/24)+1 {
			days = nil
		}
	}
	w := analysis.Window(x.report.EquityCurve, days, start, end)
	var value any
	if w.State != "unavailable" {
		value = w.Loss
		if scoped {
			if split := analysis.Split(x.report.EquityCurve, x.j.InitialCapital, start, end); split != nil {
				data["time_split"] = split
			}
		}
		if !scoped && len(days) == len(x.report.EquityCurve) {
			data["research_analysis"] = s.research(ctx, x)
			data["calendar_years"] = analysis.Years(x.report.EquityCurve, x.j.InitialCapital)
		}
	} else {
		data["missing"] = "INCOMPLETE_EQUITY_OR_CALENDAR"
	}
	data["drawdown"] = w
	data["range"] = fields{"start": start, "end": end}
	if scoped {
		data["metrics"].(fields)["max_drawdown"] = metric(q.JobId, "max_drawdown", value, start, end, "report.equity_curve")
	}
	return response(data)
}
func rules(j *job.BacktestJob) fields {
	c := j.Config
	return fields{"formula_text": j.Formula, "ranking_rule": c.RankingRule, "buy_rule": c.BuyRule, "sell_rule": c.SellRule, "position_rule": c.PositionRule, "rebalance_rule": c.RebalanceRule, "risk_rule": c.RiskRule, "trading_plan": fingerprint(c.TradingPlan), "decision_policy": fingerprint(c.DecisionPolicy)}
}
func compareInputs(a, b *evidence, expected []string) ([]string, []string) {
	reasons, changed := []string{}, []string{}
	for _, x := range []*evidence{a, b} {
		j := x.j
		if !x.complete || x.engine != engine || j.DataVersion == "" || j.Config.CoverageDigest == "" || j.Config.Adjustment == "" || len(j.Universe) == 0 || j.FormulaProfile != "tdx_daily_v1" || j.Formula == "" || j.InitialCapital <= 0 || j.Config.ExecutionMode == "" || j.Benchmark == "" || len(x.report.EquityCurve) == 0 {
			reasons = append(reasons, "missing_evidence:"+fmt.Sprint(j.ID))
		}
	}
	left, right := a.summary()["config"].(fields), b.summary()["config"].(fields)
	// Legacy requests implicitly used a fixed rate. Normalize only the
	// comparison copies and compare the schedule in both directions.
	for _, config := range []fields{left, right} {
		if _, ok := config["stamp_duty_mode"]; !ok && config["stamp_duty_rate"] != nil {
			config["stamp_duty_mode"] = "fixed"
		}
	}
	for k := range right {
		if _, ok := left[k]; !ok {
			reasons = append(reasons, "config:"+k)
		}
	}
	for k, v := range left {
		// Only the verified daily-bar engine certifies these snapshots as unused.
		if (k == "daily_snapshot" || k == "account_snapshot" || k == "indicator_revision") && a.engine == engine && b.engine == engine {
			continue
		}
		if !reflect.DeepEqual(v, right[k]) {
			reasons = append(reasons, "config:"+k)
		}
	}
	ra, rb := rules(a.j), rules(b.j)
	for k, v := range ra {
		if v != rb[k] {
			changed = append(changed, k)
		}
	}
	sort.Strings(changed)
	sort.Strings(expected)
	if !slices.Equal(changed, expected) {
		reasons = append(reasons, "unexpected_changes")
	}
	sort.Strings(reasons)
	return reasons, changed
}
func (s *BacktestServiceServer) CompareReports(ctx context.Context, q *pb.ComparisonQuery) (*pb.EvidenceResult, error) {
	owner := s.owner(ctx, q)
	a, ca := s.loadEvidence(ctx, owner, q.Baseline)
	b, cb := s.loadEvidence(ctx, owner, q.Candidate)
	if ca == "NOT_FOUND" || cb == "NOT_FOUND" {
		return reason("NOT_FOUND")
	}
	if ca != "" {
		return reason(ca)
	}
	if cb != "" {
		return reason(cb)
	}
	var objective analysis.Objective
	decoder := json.NewDecoder(strings.NewReader(q.ObjectiveJson))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&objective) != nil || len(objective.Constraints) > 16 {
		return reason("INVALID_OBJECTIVE")
	}
	for _, key := range q.ExpectedChanges {
		if _, ok := rules(a.j)[key]; !ok {
			return reason("INVALID_EXPECTED_CHANGES")
		}
	}
	reasons, changed := compareInputs(a, b, append([]string{}, q.ExpectedChanges...))
	level := comparisonLevel(a, b, reasons)
	if a.j.Config.ComparisonProof != b.j.Config.ComparisonProof {
		reasons = append(reasons, "config:comparison_proof_v1")
	}
	data := fields{"level": level, "baseline": a.summary(), "candidate": b.summary(), "changed": changed, "reasons": reasons, "comparability": "incomparable", "verdict": "unknown"}
	explainComparison(data, level, reasons, q.Baseline, q.Candidate)
	if level != "full" {
		return response(data)
	}
	left, right := a.metrics(), b.metrics()
	var checks []analysis.Delta
	verdict := "met"
	for _, c := range append([]analysis.Constraint{objective.Constraint}, objective.Constraints...) {
		d, ok := analysis.Evaluate(c, left[c.Metric], right[c.Metric])
		if !ok {
			return reason("INVALID_OBJECTIVE")
		}
		if d.Verdict != "met" {
			verdict = "unmet"
		}
		checks = append(checks, d)
	}
	data["comparability"] = "comparable"
	data["verdict"] = verdict
	data["checks"] = checks
	return response(data)
}
