package transport

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"fmt"
	bt "github.com/agoXQ/QuantLab/app/backtest/pb"
	"github.com/agoXQ/QuantLab/app/mcp/contracts"
	"github.com/agoXQ/QuantLab/app/mcp/domain/page"
	"github.com/agoXQ/QuantLab/app/mcp/infrastructure/oauth"
	"github.com/agoXQ/QuantLab/pkg/privatecommand"
	"github.com/google/uuid"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"log"
	"slices"
	"strconv"
	"strings"
	"time"
)

func (a Access) addCompute(s *mcp.Server, c contracts.Catalog, caps *Capabilities) {
	if a.Store == nil || a.Origin == "" || a.Owner != a.Principal.Owner {
		return
	}
	save := a.Strategy != nil && a.allows("research:guide", "strategy:write")
	if save || a.Backtest != nil && a.allows("backtest:run") {
		register(s, c, "operation_get", "按原权限查询操作状态、用量和执行回执。", a.operation)
		caps.Available = append(caps.Available, "operation_get")
	}
	if a.Backtest == nil {
		return
	}
	add := func(name, desc string, f func(context.Context, object) *mcp.CallToolResult) {
		if a.allows(c.Tools[name].Scopes...) {
			register(s, c, name, desc, f)
			caps.Available = append(caps.Available, name)
		}
	}
	if !a.StopRuns {
		add("backtest_batch_preview", "逐项预检 1 至 6 个回测。按原顺序返回，只轮询尚未就绪的预检。", a.batch)
		add("backtest_batch_run", "按顺序独立提交 1 至 6 个本人签名预检。每项独立占用额度，允许部分成功，断线按各自 operation_id 查单。", a.batch)
		add("backtest_preview", "按本人策略、版本和日期预检交易日与数据覆盖。可指定 initial_capital（元）、费用、滑点及 universe。data_quality_mode 默认 strict，research 剔除缺失证券。PREFLIGHT_PENDING 时保留原参数并用 options.preflight_id 轮询。非 V2 还可指定 execution_mode 和 rebalance_period。", a.preflight)
		add("backtest_run", "一次预检创建一个任务，按原 operation_id 查单。创建先预占一个名额，成功后计费，确认平台失败后释放。", a.compute)
	}
	add("backtest_cancel", "取消本人未终结任务，执行前取消释放预占，已开始执行则计费。", a.compute)
	add("backtest_list", "按创建日期、版本或原操作号分页列出本人回测。", a.jobs)
	add("backtest_report", "本人已完成任务的报告。range={start,end} 仅计算完整区间内的回撤。", a.evidence)
	add("backtest_details", "先查 capabilities.backtest_details 的分项许可。contact_admin 表示向平台管理员申请该种类，reauthorize 表示通过原客户端重新授权。按 kind=orders/trades/positions/explanations、range={start,end}、symbol、page 分页取证。", a.evidence)
	if !a.StopCompare {
		add("backtest_compare", `核验可比性。expected_changes 为规则字段名数组。objective 示例 {"metric":"max_drawdown","direction":"lower","constraints":[{"metric":"annual_return","direction":"higher","min_delta":"-2"}]}。比例差用百分点。`, a.compare)
	}
	add("backtest_status", "读取本人任务状态与报告就绪标记。", a.jobs)
}
func positive(v any) int64 {
	s, _ := v.(string)
	n, e := strconv.ParseInt(s, 10, 64)
	if e != nil || n <= 0 || fmt.Sprint(n) != s {
		return 0
	}
	return n
}
func (a Access) parsePreview(in object, call *previewCall) *mcp.CallToolResult {
	var opts struct {
		FeeOptions
		Quality  string          `json:"data_quality_mode"`
		Retry    string          `json:"retry_of_job_id"`
		Poll     string          `json:"preflight_id"`
		Capital  json.RawMessage `json:"initial_capital"`
		Universe []string        `json:"universe"`
		Mode     string          `json:"execution_mode"`
		Period   string          `json:"rebalance_period"`
	}
	if decode(in["options"], &opts) != nil {
		return failure("", "INVALID_OPTIONS", 0)
	}
	slices.Sort(opts.Universe)
	q := &bt.ResearchPreview{Universe: opts.Universe, StrategyId: positive(in["strategy_id"]), VersionId: positive(in["version_id"]), Start: in["start"].(string), End: in["end"].(string), ClientId: a.Principal.Client, GrantId: a.Principal.Grant, ExecutionMode: opts.Mode, RebalancePeriod: opts.Period}

	if len(opts.Capital) > 0 {
		fen, ok := parseFen(opts.Capital)
		if !ok {
			return failure("", "INVALID_OPTIONS", 0)
		}
		q.RunOptions = &bt.ResearchRunOptions{Version: 1, InitialCapitalFen: &fen}
	}
	if !opts.FeeOptions.apply(q) {
		return failure("", "INVALID_OPTIONS", 0)
	}
	if q.StrategyId == 0 || q.VersionId == 0 {
		return failure("", "INVALID_INPUT", 0)
	}
	if opts.Quality != "" {
		if opts.Quality != "strict" && opts.Quality != "research" {
			return failure("", "INVALID_OPTIONS", 0)
		}
		if q.RunOptions == nil {
			q.RunOptions = &bt.ResearchRunOptions{Version: 1}
		}
		q.RunOptions.DataQualityMode = &opts.Quality
	}
	if opts.Retry != "" {
		q.RetryOfJobId = positive(opts.Retry)
		if !a.allows("backtest:read") {
			return failure("", "PERMISSION_REQUIRED", 0)
		}
		if q.RetryOfJobId <= 0 || q.RunOptions != nil || len(q.Universe) > 0 || q.ExecutionMode != "" || q.RebalancePeriod != "" {
			return failure("", "INVALID_OPTIONS", 0)
		}
	}
	call.query = q
	call.poll = opts.Poll
	return nil
}

func (a Access) preflight(ctx context.Context, in object) *mcp.CallToolResult {
	return a.previews(ctx, []any{in}, false)[0]
}

func (a Access) previews(ctx context.Context, items []any, batch bool) []*mcp.CallToolResult {
	calls := make([]previewCall, len(items))
	for i, item := range items {
		call := &calls[i]
		if ctx.Err() != nil {
			call.reply = result(object{"reason": "NOT_ATTEMPTED"})
			continue
		}
		if call.reply = a.parsePreview(item.(object), call); call.reply != nil {
			continue
		}
		if batch {
			call.query.WarmupPeers = warmupPeers(items, i)
		}
		call.key = previewKey(a.Owner, call.query)
		if batch {
			call.key.slot = i + 1
		}
	}
	preflightQueue.submit(ctx, calls, batch, previewWait, a.dispatchPreviews)
	results := make([]*mcp.CallToolResult, len(items))
	for i, call := range calls {
		if call.reply != nil {
			results[i] = call.reply
			continue
		}
		results[i] = a.previewResponse(ctx, call.query, call.work)
	}
	return results
}

func (a Access) previewResponse(ctx context.Context, q *bt.ResearchPreview, w *preflightWork) *mcp.CallToolResult {
	r, e := w.response, w.err
	quality := q.GetRunOptions().GetDataQualityMode()

	if e == context.DeadlineExceeded || status.Code(e) == codes.DeadlineExceeded {
		return failure("", "PREFLIGHT_TIMEOUT", 1000)
	}
	if e != nil {
		return lookupFailure(e)
	}
	if r == nil {
		return failure("", "INVALID_RESULT", 0)
	}
	data := object{}
	if r.SummaryJson != "" && json.Unmarshal([]byte(r.SummaryJson), &data) != nil {
		return failure("", "INVALID_RESULT", 0)
	}
	if r.Reason == "" && q.RunOptions != nil && q.RunOptions.InitialCapitalFen != nil && !capitalConfirmed(data, q.RunOptions.GetInitialCapitalFen()) {
		return failure("", "CAPITAL_MISMATCH", 0)
	}
	if r.Reason == "" && !feesConfirmed(data, q.RunOptions) {
		return failure("", "FEE_MISMATCH", 0)
	}
	if r.Reason == "" && quality != "" && data["data_quality_mode"] != quality {
		return failure("", "QUALITY_MISMATCH", 0)
	}
	if quality == "research" && r.Reason == "" {
		if !researchPoolConfirmed(data, q.Universe) {
			return failure("", "UNIVERSE_MISMATCH", 0)
		}
	} else if r.Reason == "" && q.RetryOfJobId == 0 && data["backtest_exclusion"] != nil {
		if !poolConfirmed(data, q.Universe, nil) {
			return failure("", "UNIVERSE_MISMATCH", 0)
		}
	} else if len(q.Universe) > 0 && r.Reason == "" {
		var echoed []string
		if decode(data["universe"], &echoed) != nil || !slices.Equal(q.Universe, echoed) {
			return failure("", "UNIVERSE_MISMATCH", 0)
		}
	}
	data["valid"] = r.Reason == ""
	data["reason"] = r.Reason
	data["usage_delta"] = 0
	remaining, err := a.Store.Balance(ctx, a.Principal)
	if err == sql.ErrNoRows {
		return failure("", "QUOTA_EXCEEDED", 0)
	}
	if err != nil {
		return failure("", "TEMPORARY_UNAVAILABLE", 1000)
	}
	data["remaining"] = remaining
	data["can_submit"] = remaining > 0 && r.Reason == ""
	if remaining == 0 {
		data["budget_reason"] = "QUOTA_EXCEEDED"
	}
	if r.Reason != "" {
		data["next_action"] = map[string]string{
			"ALL_SECURITIES_EXCLUDED":  "所选证券全部被回测名单排除，请更换股票池或联系维护人员核实后重新预检",
			"OPENING_EVIDENCE_MISSING": "请核对有效股票池的历史开盘价与涨跌停限价，补齐证据后重新预检",
			"IDENTITY_CONFLICT":        "请核对证券交易所和上市日期，修正冲突后重新预检",
			"REFERENCE_GAP":            "核对引用证券与指数的缺失行情", "REFERENCE_WARMUP_GAP": "检查引用行情预热区间", "NO_COMPLETE_SAMPLE": "当前区间没有可交易的完整样本，调整股票池或日期后重新预检",
			"PROFILE_RETIRED": "选择受支持的日线公式版本", "NOT_FOUND": "核对账号、策略和版本",
			"PLAN_CONFLICT": "移除覆盖参数并核对原版本计划", "FORMULA_INVALID": "检查公式后另存新版本",
			"DEPENDENCY_UNVERIFIED": "核对公式依赖和历史窗口，当前无法验证",
			"INVALID_RANGE":         "核对起止日期", "INPUT_UNAVAILABLE": "核对股票池、版本和交易计划",
			"CONTEXT_NOT_ALLOWED": "持仓变量仅可用于卖出、仓位和风险规则", "REFERENCE_UNVERIFIED": "检查引用证券、指数历史行情及交易日对齐", "INVALID_OPTIONS": "核对本金、费率及历史模式起止日期", "PRICE_GAP": "检查 coverage.examples 的证券、日期和字段，补齐关键日线或明确调整样本后重新预检", "CALENDAR_GAP": "核对交易日历与预热期",
			"INPUT_SNAPSHOT_UNAVAILABLE": "原快照不可用，移除 retry_of_job_id 后重新预检",
			"NO_TRADABLE_SAMPLE":         "核对日期和股票池",
		}[r.Reason]
		return result(data)
	}
	if time.Now().UnixMilli() >= r.ExpiresMs {
		return failure("", "PREFLIGHT_EXPIRED", 0)
	}
	if w.ack {
		e = a.Store.RememberAfterAck(ctx, a.Principal, r.PreviewId, r.Digest, r.ExpiresMs, func(c context.Context) (bool, error) {
			ack := &bt.PreviewAcknowledgement{PreviewId: r.PreviewId, Digest: r.Digest, ClientId: a.Principal.Client, GrantId: a.Principal.Grant}
			confirmed, err := a.Backtest.AcknowledgePreview(privatecommand.Sign(c, a.Owner, ack), ack)
			return confirmed.GetAcknowledged(), err
		})
	} else {
		e = a.Store.Remember(ctx, a.Principal, r.PreviewId, r.Digest, r.ExpiresMs)
	}
	if e == oauth.Stale {
		return failure("", "PREFLIGHT_EXPIRED", 0)
	}
	if e != nil {
		return failure("", "TEMPORARY_UNAVAILABLE", 1000)
	}
	data["preview_id"] = r.PreviewId
	data["digest"] = r.Digest
	data["expires_at"] = time.UnixMilli(r.ExpiresMs).UTC()
	return result(data)
}
func (a Access) compute(ctx context.Context, in object) *mcp.CallToolResult {
	var c oauth.Compute
	if preview, ok := in["preview_id"].(string); ok {
		if uuid.Validate(preview) != nil {
			return failure("", "INVALID_INPUT", 0)
		}
		c.Preview = preview
		c.Digest = in["digest"].(string)
	} else {
		c.Job = positive(in["job_id"])
		if c.Job == 0 {
			return failure("", "INVALID_INPUT", 0)
		}
	}
	h := sha256.Sum256(canonical([]any{"backtest/v1", c}))
	o, e := a.Store.Accept(ctx, a.Principal, in["operation_id"].(string), h[:], c)
	if e == oauth.Budget {
		return failure("", "QUOTA_EXCEEDED", 0)
	}
	if e == oauth.Stale {
		return failure("", "PREVIEW_EXPIRED_OR_USED", 0)
	}
	return a.receipt(o, e)
}
func (a Access) jobURL(id int64) string {
	return fmt.Sprintf("%s/backtests/%d?source=mcp", a.Origin, id)
}
func (a Access) jobs(ctx context.Context, in object) *mcp.CallToolResult {
	p, _ := in["page"].(object)
	cursor, _ := p["cursor"].(string)
	limit := 20
	if n, ok := p["limit"].(float64); ok {
		limit = int(n)
	}
	q := &bt.ResearchFilter{Count: int32(limit + 1)}
	if v, ok := in["version_id"]; ok {
		q.VersionId = positive(v)
		if q.VersionId == 0 {
			return failure("", "INVALID_INPUT", 0)
		}
	}
	q.Start, _ = in["from"].(string)
	q.End, _ = in["to"].(string)
	for _, d := range []string{q.Start, q.End} {
		if _, e := time.Parse(time.DateOnly, d); d != "" && e != nil {
			return failure("", "INVALID_RANGE", 0)
		}
	}
	if q.Start > q.End && q.End != "" {
		return failure("", "INVALID_RANGE", 0)
	}
	_, single := in["job_id"]
	if single {
		q.JobId = positive(in["job_id"])
		if q.JobId == 0 {
			return failure("", "INVALID_INPUT", 0)
		}
	}
	if id, ok := in["operation_id"].(string); ok {
		job, e := a.Store.ReadJobID(ctx, a.Principal, id)
		if e != nil || job <= 0 {
			return failure("", "NOT_FOUND", 0)
		}
		q.JobId = job
	}
	binding := fmt.Sprintf("jobs:%d:%s:%d:%d:%s:%s", a.Owner, a.Principal.Client, q.JobId, q.VersionId, q.Start, q.End)
	before, e := page.Parse(a.Secret, binding, cursor)
	if e != nil {
		return failure("", "INVALID_CURSOR", 0)
	}
	q.Before = before
	ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	r, e := a.Backtest.ResearchJobs(privatecommand.Sign(ctx, a.Owner, q), q)
	if e != nil {
		return lookupFailure(e)
	}
	items := []object{}
	next := ""
	for _, v := range r.Jobs {
		if len(items) == limit {
			next = page.Sign(a.Secret, binding, before)
			break
		}
		before = v.Id
		item := object{"job_id": fmt.Sprint(v.Id), "strategy_id": fmt.Sprint(v.StrategyId), "version_id": fmt.Sprint(v.VersionId), "status": v.Status, "progress": v.Progress, "report_ready": v.ReportReady, "reason": v.Reason, "start": v.Start, "end": v.End, "created_at": v.Created, "usage_delta": 0, "url": fmt.Sprintf("%s/backtests/%d", a.Origin, v.Id)}
		item["error_code"] = v.ErrorCode
		item["stage"] = v.Stage
		item["stage_elapsed_ms"] = v.StageElapsedMs
		if v.FilterMode != "" {
			item["filter_mode"] = v.FilterMode
			if v.FilterStart != "" {
				item["filter_start"] = v.FilterStart
			}
		}
		if len(v.Differences) > 0 {
			item["differences"] = v.Differences
		}
		item["diagnostic_id"] = v.DiagnosticId
		item["quota_status"] = v.QuotaStatus
		item["retryable"] = v.Retryable
		item["requires_new_preview"] = v.RequiresNewPreview
		if v.Charged {
			applyUsage(ctx, a, item, v.Id)
			// The terminal event can precede the ledger decision. Keep the
			// reservation visible without presenting it as a final debit.
			if v.QuotaStatus == "pending" && item["quota_status"] == "held" {
				item["quota_status"] = "pending"
			}
			item["url"] = a.jobURL(v.Id)
		}
		if q := v.Scheduling; q != nil {
			item["queue_position"] = nil
			if q.QueuePosition > 0 {
				item["queue_position"] = q.QueuePosition
			}
			item["queued_ms"] = q.QueuedMs
			item["stage"] = q.Stage
			item["stage_elapsed_ms"] = q.StageElapsedMs
			item["sampled_at"] = q.SampledAt
			item["estimated_finish_at"] = nil
			if q.EstimatedFinishAt != "" {
				item["estimated_finish_at"] = q.EstimatedFinishAt
			}
		}
		if !v.ReportReady && v.Status != "cancelled" && v.Status != "failed" {
			item["report_state"] = "REPORT_PENDING"
			item["retry_after_ms"] = 3000
		}
		if v.Status == "failed" || v.Status == "cancelled" {
			item["next_action"] = "核对任务和额度，原因未知时请联系支持。"
			if v.GetRetryable() {
				item["next_action"] = "核实原版本仍可用后再重试。"
			}
			if v.GetRequiresNewPreview() {
				item["next_action"] = "修正输入后重新预检。"
			}
		}
		if single {
			return result(item)
		}
		items = append(items, item)
	}
	if single {
		return failure("", "NOT_FOUND", 0)
	}
	return result(object{"items": items, "has_more": next != "", "next_cursor": next, "count": len(items)})
}
func DispatchCompute(ctx context.Context, s oauth.Store, client bt.BacktestServiceClient) error {
	o, e := s.ClaimCompute(ctx)
	if e != nil {
		return e
	}
	if o.Action != "backtest_run" {
		short, cancel := context.WithTimeout(ctx, 20*time.Second)
		defer cancel()
		ctx = short
	}
	unknown := func() error { return s.Resolve(ctx, o, 0, 0, "UNKNOWN") }
	var r *bt.ResearchReceipt
	if o.Attempt > 1 {
		q := &bt.ReceiptQuery{CommandId: o.Command}
		r, e = client.GetCommandResult(privatecommand.Sign(ctx, o.Owner, q), q)
		if e != nil {
			return unknown()
		}
	}
	if r == nil || r.State == "unknown" {
		var c oauth.Compute
		if json.Unmarshal(o.Payload, &c) != nil {
			return unknown()
		}
		q := &bt.ResearchCommand{CommandId: o.Command, ClientId: o.Client, GrantId: c.Grant, PreviewId: c.Preview, Digest: c.Digest, AcceptedMs: c.Accepted, JobId: c.Job, Action: o.Action}
		signed := privatecommand.Sign(ctx, o.Owner, q)
		if o.Action == "backtest_run" {
			r, e = client.CreateFromPreview(signed, q)
		} else {
			r, e = client.CancelByCommand(signed, q)
		}
	}
	if e != nil {
		return unknown()
	}
	if r.GetState() == "rejected" && r.Reason != "" {
		return s.Resolve(ctx, o, 0, 0, r.Reason)
	}
	if r.GetState() != "committed" || r.JobId <= 0 {
		return unknown()
	}
	o.Job = r.JobId
	o.JobStatus = strings.ToLower(r.JobStatus)
	return s.Resolve(ctx, o, 0, 0, "")
}
func RunCompute(ctx context.Context, s oauth.Store, client bt.BacktestServiceClient) {
	go reconcileTerminals(ctx, s, client)
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	audit := time.NewTicker(time.Minute)
	defer audit.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-audit.C:
			gc, stop := context.WithTimeout(ctx, 3*time.Second)
			if err := ReleaseUnused(gc, s, client); err != nil {
				log.Print("MCP preview cleanup deferred")
			}
			stop()
			c, cancel := context.WithTimeout(ctx, 3*time.Second)
			n, e := s.Overdue(c)
			cancel()
			if e != nil || n > 0 {
				log.Printf("MCP reservation audit requires attention, overdue=%d", n)
			}
		case <-tick.C:
			c, cancel := context.WithTimeout(ctx, 175*time.Second)
			e := DispatchCompute(c, s, client)
			cancel()
			if e != nil && e != sql.ErrNoRows {
				log.Print("MCP compute dispatch interrupted")
			}
		}
	}
}
