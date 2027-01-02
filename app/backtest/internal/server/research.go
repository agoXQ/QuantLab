package server

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"fmt"

	"github.com/agoXQ/QuantLab/app/backtest/internal/logic"

	"os"
	"regexp"
	"strconv"
	"time"

	app "github.com/agoXQ/QuantLab/app/backtest/application/backtest"
	job "github.com/agoXQ/QuantLab/app/backtest/domain/backtestjob"
	"github.com/agoXQ/QuantLab/app/backtest/domain/strategysync"
	vo "github.com/agoXQ/QuantLab/app/backtest/domain/valueobject"
	pg "github.com/agoXQ/QuantLab/app/backtest/infrastructure/repository/postgres"
	"github.com/agoXQ/QuantLab/app/backtest/internal/svc"
	"github.com/agoXQ/QuantLab/app/backtest/pb"
	market "github.com/agoXQ/QuantLab/app/market/infrastructure/postgres"
	ingest "github.com/agoXQ/QuantLab/app/market/infrastructure/postgres/market_ingest"
	"github.com/agoXQ/QuantLab/pkg/privatecommand"
	"github.com/agoXQ/QuantLab/pkg/replaydata"
	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
)

var denied = status.Error(codes.PermissionDenied, "research unavailable")
var unavailable = status.Error(codes.Unavailable, "research temporarily unavailable")

func (s *BacktestServiceServer) owner(ctx context.Context, in proto.Message) int64 {
	v := metadata.ValueFromIncomingContext(ctx, "x-user-id")
	if len(v) != 1 || s.svcCtx.DB == nil {
		return 0
	}
	id, e := strconv.ParseInt(v[0], 10, 64)
	if e != nil || !privatecommand.Valid(ctx, id, in) {
		return 0
	}
	return id
}
func cryptPreview() (cipher.AEAD, error) {
	key := sha256.Sum256([]byte("backtest/preview/v1/" + os.Getenv("MCP_BACKTEST_SECRET")))
	b, e := aes.NewCipher(key[:])
	if e != nil {
		return nil, e
	}
	return cipher.NewGCMWithRandomNonce(b)
}

const engine = "daily-v1/plan-2"

type frozen struct {
	Job                       *job.BacktestJob
	Coverage, Version, Engine string
	Summary                   json.RawMessage `json:",omitempty"`
}

func fingerprint(v any) string {
	b, _ := json.Marshal(v)
	return fmt.Sprintf("sha256:%x", sha256.Sum256(b))
}

type resolver interface {
	ResolveInputs(context.Context, app.CreateBacktestRequest) (*job.BacktestJob, error)
}

func config(q *pb.ResearchPreview, v *strategysync.StrategySnapshot) (job.Config, error) {
	c := job.DefaultConfig()
	c.BuyRule = v.BuyRule
	c.SellRule = v.SellRule
	c.PositionRule = v.PositionRule
	c.RankingRule = v.RankingRule
	c.RebalanceRule = v.RebalanceRule
	c.RiskRule = v.RiskRule
	if v.TradingPlan != nil {
		if v.TradingPlan.Version != 2 || q.RebalancePeriod != "" || q.ExecutionMode != "" {
			return c, denied
		}
		c.TradingPlan = v.TradingPlan.Clone()
	} else {
		var e error
		if q.ExecutionMode != "" {
			c.ExecutionMode, e = vo.ParseExecutionMode(q.ExecutionMode)
			if e != nil {
				return c, e
			}
		}
		if q.RebalancePeriod != "" {
			c.RebalanceFrequency, e = vo.ParseRebalanceFrequency(q.RebalancePeriod)
			if e != nil {
				return c, e
			}
		}
	}
	c.Normalize()
	return c, nil
}

var stockCode = regexp.MustCompile("^[0-9]{6}$")

func (s *BacktestServiceServer) Preflight(ctx context.Context, q *pb.ResearchPreview) (*pb.PreflightResult, error) {
	owner := s.owner(ctx, q)
	if owner == 0 || uuid.Validate(q.GrantId) != nil || q.ClientId == "" {
		return nil, denied
	}

	one := &singlePreview{ctx: ctx}
	if err := s.prepareItems(ctx, owner, []*pb.PreflightItem{{Slot: 1, Preview: q}}, one); err != nil {
		return nil, err
	}
	return one.result, one.err
}

// resolve validates the individual strategy before it can share any input.
func (s *BacktestServiceServer) resolvePreview(ctx context.Context, owner int64, p *previewPlan) (*pb.PreflightResult, error) {
	q := p.item.Preview
	sc := s.svcCtx
	resolve, ok := sc.BacktestSvc.(resolver)
	if !ok || sc.Queue == nil || sc.StrategyResolver == nil || sc.MarketDataDB == nil {
		return nil, unavailable
	}
	fail := func(reason string) (*pb.PreflightResult, error) { return &pb.PreflightResult{Reason: reason}, nil }
	a, e := vo.ParseDate(q.Start)
	b, e2 := vo.ParseDate(q.End)
	if e != nil || e2 != nil || a.After(b) {
		return fail("INVALID_RANGE")
	}
	v, e := sc.StrategyResolver.Resolve(ctx, q.StrategyId, q.VersionId)
	if e != nil || v == nil || v.AuthorID != owner || v.StrategyID != q.StrategyId || v.VersionID != q.VersionId {
		return fail("NOT_FOUND")
	}
	if v.FormulaProfile != "tdx_daily_v1" {
		return fail("PROFILE_RETIRED")
	}
	if q.RetryOfJobId != 0 {
		if q.RetryOfJobId < 0 || q.RunOptions != nil || len(q.Universe) != 0 || q.ExecutionMode != "" || q.RebalancePeriod != "" {
			return fail("INVALID_OPTIONS")
		}
		return retryPreview(ctx, sc.DB, sc.MarketDataDB, owner, q, fingerprint(v))
	}
	cfg, e := config(q, v)
	if e != nil {
		return fail("PLAN_CONFLICT")
	}
	mode := "strict"
	optionSources := map[string]string{}
	if q.RunOptions != nil && q.RunOptions.DataQualityMode != nil {
		mode = q.RunOptions.GetDataQualityMode()
		if mode != "strict" && mode != "research" {
			return fail("INVALID_OPTIONS")
		}
		optionSources["data_quality_mode"] = "options"
	}
	capital, validOptions := applyResearchOptions(q.RunOptions, &cfg, a, b, optionSources)
	if !validOptions {
		return fail("INVALID_OPTIONS")
	}
	for i, code := range q.Universe {
		if !stockCode.MatchString(code) || i > 0 && q.Universe[i-1] >= code {
			return fail("INVALID_UNIVERSE")
		}
	}
	j, e := resolve.ResolveInputs(ctx, app.CreateBacktestRequest{Universe: q.Universe, UserID: owner, StrategyID: v.StrategyID, VersionID: v.VersionID, Formula: v.FormulaText, FormulaProfile: v.FormulaProfile, Config: cfg, Range: vo.DateRange{Start: a, End: b}, InitialCapital: capital, Benchmark: "000300"})
	if e != nil || j.DataVersion == "" {
		return fail("INPUT_UNAVAILABLE")
	}
	j.Config.ResearchIndex = false
	if len(q.WarmupPeers) > 6 {
		return fail("INVALID_OPTIONS")
	}
	if len(q.WarmupPeers) > 0 {
		if _, reason := svc.PrepareResearch(ctx, j, sc.Config.MarketData.Adjustment); reason == "" {
			j.Config.RequiredBars = j.Config.LookbackBars
			for _, peerRef := range q.WarmupPeers {
				sid, vid := peerRef.GetStrategyId(), peerRef.GetVersionId()
				if sid == v.StrategyID && vid == v.VersionID {
					continue
				}
				p, err := sc.StrategyResolver.Resolve(ctx, sid, vid)
				if err != nil || p == nil || p.AuthorID != owner || p.StrategyID != sid || p.VersionID != vid || p.FormulaProfile != v.FormulaProfile {
					continue
				}
				pc, err := config(q, p)
				if err != nil {
					continue
				}
				peer := &job.BacktestJob{Range: j.Range, Config: pc, Formula: p.FormulaText, FormulaProfile: p.FormulaProfile}
				if _, why := svc.PrepareResearch(ctx, peer, sc.Config.MarketData.Adjustment); why == "" {
					j.Config.LookbackBars = max(j.Config.LookbackBars, peer.Config.LookbackBars)
				}
			}
		}
	}

	p.job, p.version, p.mode, p.config, p.sources = j, fingerprint(v), mode, cfg, optionSources
	p.historical = historicalDefault(j, mode, q.Universe, sc.Config.MarketData.Adjustment)
	return nil, nil
}

func discloseExclusions(summary map[string]any, j *job.BacktestJob, requested []string) {
	if b := j.Config.BacktestExclusion; b != nil {
		summary["backtest_exclusion"] = b.Summary()
		summary["requested_universe_count"] = b.CandidateCount
		summary["requested_universe_digest"] = b.CandidateDigest
		if len(requested) > 0 {
			summary["requested_universe"] = requested
		}
		if len(b.Excluded) > 0 {
			summary["coverage_scope"] = "checked_pool"
		}
	}
}

func (p *previewPlan) summarize(cov *market.CoverageDetails) (*pb.PreflightResult, error) {
	j, q, mode, cfg, optionSources, report := p.job, p.item.Preview, p.mode, p.config, p.sources, p.report
	j.Config.Sessions = cov.SessionsProof
	requested := j.Universe
	reason := cov.Reason
	if mode == "research" && (cov.Ready || cov.Reason == "PRICE_GAP") {
		var effective []string
		effective, j.Config.Sample, reason = svc.FilterSample(requested, cov)
		if j.Config.Sample != nil {
			j.Universe = effective
		}
	}
	j.Config.WarmupStart = cov.WarmupStart
	j.Config.CoverageDigest = cov.Fingerprint
	if cov.TradingDigest != "" {
		j.Config.ComparisonProof = comparisonProof(j, cov.TradingDigest, q.Start)
	}
	sampled := mode == "research" && j.Config.Sample != nil
	if reason == "" && j.Config.SettlementVersion == "cash_v1" && !hasOpeningProof(j.Config.Sessions, sampled) {
		reason = "OPENING_EVIDENCE_MISSING"
	}
	if reason == "CALENDAR_GAP" && j.Config.RequiredBars > 0 && j.Config.LookbackBars > j.Config.RequiredBars {
		reason = "WARMUP_INSUFFICIENT"
	}
	sources := map[string]string{"selection": "version", "ranking": "default", "buy": "default", "sell": "default", "position": "default", "rebalance": "default", "risk": "disabled", "fees": "platform", "capital": "platform", "adjustment": "platform", "execution": "platform"}
	for k, v := range optionSources {
		sources[k] = v
	}
	for field, rule := range map[string]string{"ranking": cfg.RankingRule, "buy": cfg.BuyRule, "sell": cfg.SellRule, "position": cfg.PositionRule, "rebalance": cfg.RebalanceRule, "risk": cfg.RiskRule} {
		if rule != "" {
			sources[field] = "version"
		}
	}
	if plan := cfg.TradingPlan; plan != nil {
		sources["buy"] = "plan"
		sources["sell"] = "plan"
		sources["position"] = "plan"
		if plan.Rebalance != "" || plan.Period != "" {
			sources["rebalance"] = "plan"
		}
		if plan.FreezeDrawdown > 0 || plan.LiquidateDrawdown > 0 {
			sources["risk"] = "plan"
		}
	}
	if q.RebalancePeriod != "" {
		sources["rebalance"] = "options"
	}
	if q.ExecutionMode != "" {
		sources["execution"] = "options"
	}
	summary := map[string]any{"sources": sources, "require_plan_version": cfg.TradingPlan.GetVersion(), "dependencies": svc.Coverage(j).Required, "coverage": cov, "config": j.Config, "capital": j.InitialCapital, "benchmark": j.Benchmark, "engine": engine, "price_version": j.DataVersion, "daily_snapshot": j.DailySnapshotID, "account_snapshot": j.AccountSnapshotID, "indicator_revision": j.IndicatorRevision, "universe_count": len(j.Universe), "universe_digest": fingerprint(j.Universe), "sample_warning": "当前上市股票池，存在历史样本偏差", "execution": "次日开盘撮合", "task_count": 1, "strategy_id": fmt.Sprint(j.StrategyID), "version_id": fmt.Sprint(j.VersionID), "start": q.Start, "end": q.End, "profile": j.FormulaProfile, "selection": j.Formula}
	summary["data_quality_mode"] = mode
	if mode == "research" {
		if len(q.Universe) > 0 {
			summary["requested_universe"] = requested
		}
		summary["requested_universe_count"] = len(requested)
		summary["quality_warning"] = svc.QualityWarning
		if selection := j.Config.Sample; selection != nil {
			summary["requested_universe_digest"] = selection.RequestedDigest
			summary["excluded_symbols"] = selection.Excluded
			summary["excluded_count"] = len(selection.Excluded)
			summary["coverage_scope"] = "requested_universe"
			summary["effective_pool_ready"] = reason == ""
		}
	}
	publicConfig := j.Config
	publicConfig.Sessions = nil
	if s := j.Config.Sessions; s != nil {
		if s.History != nil {
			summary["historical_evidence"] = s.History
			if s.Retired != nil {
				summary["data_quality"] = s.Retired.Quality(len(j.Universe), len(requested))
			}
			summary["sample_warning"] = "沪深按事后上市退市区间动态纳入，其他证券沿用数据库边界。缺失样本排除，原价成交，补充因子仅用于核验。"
		}
		if o := s.Opening; o != nil {
			summary["opening_limits"] = openingFields(o, fingerprint(o), j.Config.BacktestExclusion != nil && len(j.Config.BacktestExclusion.Excluded) > 0)
			if sampled {
				summary["effective_opening_limits"] = openingCounts(o, sampled)
			}
		}
		summary["verified_halt_days"] = s.Count()
		summary["listing_boundaries"] = len(s.Listing)
	}
	discloseAccount(summary, j.Config.ReplayData)
	if r := j.Config.ReplayData; r != nil && len(r.IndexEvidence) > 0 {
		summary["index_warning"] = svc.IndexWarning
		summary["index_reconstruction"] = job.IndexSummary(r.IndexEvidence)
	}
	summary["market_data_warnings"] = marketWarnings(j.Config.Sessions, j.Config.Adjustment, sampled)
	publicConfig.Sample = nil
	publicConfig.BacktestExclusion = nil
	publicConfig.ReplayData = nil
	summary["config"] = publicConfig
	if j.Config.ReplayData != nil {
		summary["replay_data_digest"] = fingerprint(j.Config.ReplayData)
		if r := j.Config.ReplayData; len(r.Disclosures) > 0 {
			summary["disclosure_reconstruction"] = disclosureSummary(r.Disclosures)
		}
		if len(j.Config.ReplayData.Exclusions) > 0 {
			summary["reference_exclusions"] = j.Config.ReplayData.Exclusions
		}
	}
	if j.Config.RequiredBars > 0 {
		summary["required_bars"] = j.Config.RequiredBars
		summary["effective_bars"] = j.Config.LookbackBars
	}
	report.AddTo(summary)
	if j.Config.FilterMode != "" {
		summary["filter_mode"] = j.Config.FilterMode
		summary["filter_start"] = j.Config.FilterStart
	}
	if reason == "" && (cov.Ready || j.Config.Sample != nil) {
		summary["data_status"] = "ready"
	} else {
		summary["data_status"] = "restricted"
		summary["backtest_ready"] = false
	}
	if len(q.Universe) > 0 {
		summary["universe"] = j.Universe
		summary["sample_warning"] = "指定股票池，结果仅适用于所选样本"
	}
	discloseExclusions(summary, j, q.Universe)
	raw, e := json.Marshal(summary)
	if e != nil {
		return nil, unavailable
	}
	result := &pb.PreflightResult{SummaryJson: string(raw), Reason: reason}
	if reason != "" || (!cov.Ready && j.Config.Sample == nil) {
		return result, nil
	}

	p.summary = summary
	return nil, nil
}
func (p *previewPlan) publish(ctx context.Context, db *sql.DB) (*pb.PreflightResult, error) {
	id := uuid.NewString()
	dst, e := db.BeginTx(ctx, nil)
	if e != nil {
		return nil, unavailable
	}
	defer dst.Rollback()
	j, q, summary := p.job, p.item.Preview, p.summary
	if e = p.input.Publish(ctx, dst, j, id); e != nil {
		return nil, unavailable
	}
	summary["snapshot_id"] = j.Config.SnapshotID
	summary["snapshot_format"] = j.Config.SnapshotFormat
	raw, e := json.Marshal(summary)
	if e != nil {
		return nil, unavailable
	}
	return sealPreview(ctx, dst, j.UserID, q, id, frozen{j, j.Config.CoverageDigest, p.version, engine, raw})
}

type previewDeliveryKey struct{}

func sealPreview(ctx context.Context, dst *sql.Tx, owner int64, q *pb.ResearchPreview, id string, input frozen) (*pb.PreflightResult, error) {
	result := &pb.PreflightResult{SummaryJson: string(input.Summary)}
	data, e := json.Marshal(input)
	if e != nil {
		return nil, unavailable
	}
	digest := fingerprint(input)
	aead, e := cryptPreview()
	if e != nil {
		return nil, unavailable
	}
	var expires time.Time
	var delivery int
	if needsAck, _ := ctx.Value(previewDeliveryKey{}).(bool); needsAck {
		delivery = 1
	}
	e = dst.QueryRowContext(ctx, `INSERT INTO backtest_preflight(id,owner_id,client_id,grant_id,digest,body,expires_at,delivery) VALUES($1,$2,$3,$4,$5,$6,clock_timestamp()+interval '10 minutes',$7) RETURNING expires_at`, id, owner, q.ClientId, q.GrantId, digest, aead.Seal(nil, nil, data, []byte(id+digest)), delivery).Scan(&expires)
	if e != nil {
		return nil, unavailable
	}
	if e = dst.Commit(); e != nil {
		return nil, unavailable
	}
	result.ExpiresMs = expires.UnixMilli()
	result.Digest = digest
	result.PreviewId = id
	return result, nil
}

type rowReader interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

func receipt(ctx context.Context, db rowReader, owner int64, key string, hash []byte) (*pb.ResearchReceipt, error) {
	var saved []byte
	r := &pb.ResearchReceipt{State: "committed"}
	err := db.QueryRowContext(ctx, "SELECT fingerprint,job_id,job_status,reason FROM backtest_command_receipt WHERE command_id=$1 AND owner_id=$2", key, owner).Scan(&saved, &r.JobId, &r.JobStatus, &r.Reason)
	if err == sql.ErrNoRows {
		return &pb.ResearchReceipt{State: "unknown"}, nil
	}
	if err != nil {
		return nil, unavailable
	}
	if hash != nil && !bytes.Equal(saved, hash) {
		return nil, denied
	}
	if r.Reason != "" {
		r.State = "rejected"
	}
	return r, nil
}
func (s *BacktestServiceServer) GetCommandResult(ctx context.Context, q *pb.ReceiptQuery) (*pb.ResearchReceipt, error) {
	owner := s.owner(ctx, q)
	if owner == 0 || uuid.Validate(q.CommandId) != nil {
		return nil, denied
	}
	return receipt(ctx, s.svcCtx.DB, owner, q.CommandId, nil)
}
func (s *BacktestServiceServer) CreateFromPreview(ctx context.Context, q *pb.ResearchCommand) (*pb.ResearchReceipt, error) {
	return s.command(ctx, q, "backtest_run")
}
func (s *BacktestServiceServer) CancelByCommand(ctx context.Context, q *pb.ResearchCommand) (*pb.ResearchReceipt, error) {
	return s.command(ctx, q, "backtest_cancel")
}
func (s *BacktestServiceServer) command(ctx context.Context, q *pb.ResearchCommand, action string) (*pb.ResearchReceipt, error) {
	owner := s.owner(ctx, q)
	if owner == 0 || q.Action != action || uuid.Validate(q.CommandId) != nil {
		return nil, denied
	}
	tx, e := s.svcCtx.DB.BeginTx(ctx, nil)
	if e != nil {
		return nil, unavailable
	}
	defer tx.Rollback()
	if _, e = tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1,0))", q.CommandId); e != nil {
		return nil, unavailable
	}
	hash := []byte(fingerprint(q))
	r, e := receipt(ctx, tx, owner, q.CommandId, hash)
	if e != nil || r.State != "unknown" {
		return r, e
	}
	if action == "backtest_run" {
		r, e = s.create(ctx, tx, owner, q)
	} else {
		r = &pb.ResearchReceipt{JobId: q.JobId}
		e = tx.QueryRowContext(ctx, "SELECT status FROM backtest_job WHERE id=$1 AND user_id=$2 FOR NO KEY UPDATE", q.JobId, owner).Scan(&r.JobStatus)
		if e == sql.ErrNoRows {
			e = nil
			r.Reason = "NOT_FOUND"
			r.JobId = 0
		} else if e == nil && (r.JobStatus == "CREATED" || r.JobStatus == "QUEUED" || r.JobStatus == "RUNNING") {
			_, e = tx.ExecContext(ctx, "UPDATE backtest_job SET status='CANCELLED',finished_at=now(),error_message='cancelled by owner' WHERE id=$1", q.JobId)
			r.JobStatus = "CANCELLED"
		}
	}
	if e != nil {
		return nil, unavailable
	}
	r.State = "committed"
	if r.Reason != "" {
		r.State = "rejected"
	}
	_, e = tx.ExecContext(ctx, `INSERT INTO backtest_command_receipt(command_id,owner_id,fingerprint,job_id,job_status,reason,action) VALUES($1,$2,$3,$4,$5,$6,$7)`, q.CommandId, owner, hash, r.JobId, r.JobStatus, r.Reason, action)
	if e == nil && action == "backtest_run" && r.Reason != "" {
		// Match the bound command, never just the ID supplied by the rejected caller.
		_, e = tx.ExecContext(ctx, `WITH rejected AS (
 UPDATE backtest_preflight SET body=NULL WHERE command_id=$1 AND owner_id=$2 AND delivery=2 RETURNING id
 ) DELETE FROM replay_ref r USING rejected p WHERE r.kind='preview' AND r.subject_id=p.id::text`, q.CommandId, owner)
	}
	if e != nil || tx.Commit() != nil {
		return nil, unavailable
	}
	return r, nil
}
func (s *BacktestServiceServer) create(ctx context.Context, tx *sql.Tx, owner int64, q *pb.ResearchCommand) (*pb.ResearchReceipt, error) {
	reject := func(reason string) (*pb.ResearchReceipt, error) { return &pb.ResearchReceipt{Reason: reason}, nil }
	if uuid.Validate(q.PreviewId) != nil || uuid.Validate(q.GrantId) != nil {
		return reject("PREVIEW_INVALID")
	}
	var data []byte
	var delivery int
	e := tx.QueryRowContext(ctx, `UPDATE backtest_preflight SET command_id=$1 WHERE id=$2 AND owner_id=$3 AND grant_id=$4 AND client_id=$5 AND digest=$6 AND command_id IS NULL AND delivery IN (0,2)
 AND $7::timestamptz>=date_trunc('milliseconds',created_at) AND $7<date_trunc('milliseconds',expires_at) AND $7<=clock_timestamp() RETURNING body,delivery`, q.CommandId, q.PreviewId, owner, q.GrantId, q.ClientId, q.Digest, time.UnixMilli(q.AcceptedMs)).Scan(&data, &delivery)
	if e == sql.ErrNoRows {
		return reject("PREVIEW_EXPIRED_OR_USED")
	}
	if e != nil {
		return nil, e
	}
	a, e := cryptPreview()
	if e != nil {
		return nil, e
	}
	b, e := a.Open(nil, nil, data, []byte(q.PreviewId+q.Digest))
	if e != nil {
		return reject("SNAPSHOT_UNAVAILABLE")
	}
	var f frozen
	if json.Unmarshal(b, &f) != nil || f.Job == nil || f.Engine != engine || fingerprint(f) != q.Digest {
		return reject("PREVIEW_CHANGED")
	}
	j := f.Job
	if j.Config.RetryOfJobID == 0 && j.Config.SettlementVersion != "cash_v1" {
		return reject("PREVIEW_CHANGED")
	}
	if j.UserID != owner || j.Validate() != nil {
		return reject("INVALID_JOB")
	}
	sc := s.svcCtx
	// Only submission of a new preview consults live coverage. Jobs already
	// accepted and retries of the original version keep their immutable inputs.
	if (j.Config.SnapshotID != "" || j.Config.SnapshotFormat != 0) && j.Config.RetryOfJobID == 0 {
		ok, err := recheckPreview(ctx, sc, j)
		if err != nil {
			return nil, unavailable
		}
		if !ok {
			return reject("PREVIEW_CHANGED")
		}
	}
	if sc.Queue == nil || sc.StrategyResolver == nil || sc.MarketDataDB == nil {
		return nil, unavailable
	}
	if svc.VerifyAccount(ctx, sc.MarketDataDB, j, j.Config.RetryOfJobID == 0) != nil {
		return reject("PREVIEW_CHANGED")
	}
	v, e := sc.StrategyResolver.Resolve(ctx, j.StrategyID, j.VersionID)
	if e != nil {
		return nil, e
	}
	if v == nil || v.AuthorID != owner || fingerprint(v) != f.Version {
		return reject("BASE_CHANGED")
	}
	if j.Config.SnapshotID != "" || j.Config.SnapshotFormat != 0 {
		var key string
		e = tx.QueryRowContext(ctx, "SELECT r.snapshot_id FROM replay_ref r JOIN replay_manifest m USING(snapshot_id) WHERE r.kind='preview' AND r.subject_id=$1 AND m.owner_id=$2 AND m.state='ready' FOR UPDATE OF r FOR SHARE OF m", q.PreviewId, owner).Scan(&key)
		if e == sql.ErrNoRows {
			return reject("SNAPSHOT_UNAVAILABLE")
		}
		if e != nil {
			return nil, e
		}
		if key != j.Config.SnapshotID || j.Config.SnapshotFormat != 2 || j.Config.CoverageDigest != f.Coverage {
			return reject("SNAPSHOT_UNAVAILABLE")
		}
	} else {
		if j.Config.RetryOfJobID == 0 {
			view, e := sc.MarketDataDB.BeginTx(ctx, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
			if e != nil {
				return nil, unavailable
			}
			ok, e := svc.RecheckExclusions(ctx, view, j)
			view.Rollback()
			if e != nil {
				return nil, unavailable
			}
			if !ok {
				return reject("PREVIEW_CHANGED")
			}
		}
		if j.Config.DependencyDigest != "" {
			candidate := *j
			candidate.Universe = svc.OriginalPool(j)
			candidate.Config.ReplayData = nil
			report, reason, proofErr := svc.PrepareSnapshot(ctx, sc.MarketDataDB, &candidate, sc.Config.MarketData.Adjustment, sc.IndicatorSource)
			if proofErr != nil {
				return nil, unavailable
			}
			if fingerprint(candidate.Config.ReplayData) != fingerprint(j.Config.ReplayData) {
				return reject("PREVIEW_CHANGED")
			}
			if reason != "" || report.Digest != j.Config.DependencyDigest {
				return reject("PREVIEW_CHANGED")
			}
		}
		if j.Config.Adjustment != svc.Adjustment(sc.Config.MarketData.Adjustment) {
			return reject("PREVIEW_CHANGED")
		}
		ok, e := svc.VerifyFrozenCoverage(ctx, sc.MarketDataDB, j)
		if e != nil {
			return nil, e
		}
		if !ok || j.Config.CoverageDigest != f.Coverage {
			return reject("SNAPSHOT_UNAVAILABLE")
		}
	}
	j.CreatedAt = time.UnixMilli(q.AcceptedMs).UTC()
	if j.Config.SnapshotFormat == 0 {
		if _, e = tx.ExecContext(ctx, "UPDATE backtest_preflight SET body=NULL WHERE id=$1", q.PreviewId); e != nil {
			return nil, e
		}
	}
	if delivery == 2 {
		recordProjection(&j.Config)
	}
	if e = pg.InsertJob(ctx, tx, j); e != nil {
		return nil, e
	}
	if j.Config.SnapshotID != "" {
		if _, e = tx.ExecContext(ctx, "UPDATE replay_ref SET kind='job',subject_id=$2 WHERE kind='preview' AND subject_id=$1", q.PreviewId, strconv.FormatInt(j.ID, 10)); e != nil {
			return nil, e
		}
	}
	_, e = tx.ExecContext(ctx, "INSERT INTO backtest_dispatch(job_id,input_digest,coverage,engine_version) VALUES($1,$2,$3,$4)", j.ID, q.Digest, f.Coverage, f.Engine)
	return &pb.ResearchReceipt{JobId: j.ID, JobStatus: string(j.Status)}, e
}
func (s *BacktestServiceServer) ResearchJobs(ctx context.Context, q *pb.ResearchFilter) (*pb.ResearchPage, error) {
	owner := s.owner(ctx, q)
	if owner == 0 || q.Count < 1 || q.Count > 101 {
		return nil, denied
	}
	rows, e := s.svcCtx.DB.QueryContext(ctx, `SELECT j.id,coalesce(j.strategy_id,0),coalesce(j.version_id,0),lower(j.status),coalesce(j.progress,0),
 j.status='COMPLETED' AND EXISTS(SELECT FROM backtest_report WHERE job_id=j.id),d.job_id IS NOT NULL,
 to_char(j.start_date,'YYYY-MM-DD'),to_char(j.end_date,'YYYY-MM-DD'),extract(epoch from j.created_at)::bigint,
 CASE WHEN j.status='FAILED' THEN 'EXECUTION_FAILED' ELSE '' END,j.config->'execution',coalesce(j.config->>'filter_mode',''),coalesce(j.config->>'filter_start',''),
 greatest(0,floor(extract(epoch from (now()-d.created_at))*1000)::bigint)
 FROM backtest_job j LEFT JOIN backtest_dispatch d ON d.job_id=j.id WHERE user_id=$1 AND ($2::bigint=0 OR j.id=$2)
 AND ($3::bigint=0 OR j.version_id=$3) AND ($4::bigint=0 OR j.id<$4)
 AND ($5::text='' OR (j.created_at AT TIME ZONE 'Asia/Shanghai')::date>=NULLIF($5,'')::date)
 AND ($6::text='' OR (j.created_at AT TIME ZONE 'Asia/Shanghai')::date<=NULLIF($6,'')::date)
 ORDER BY j.id DESC LIMIT $7`, owner, q.JobId, q.VersionId, q.Before, q.Start, q.End, q.Count)
	if e != nil {
		return nil, unavailable
	}
	defer rows.Close()
	out := &pb.ResearchPage{}
	for rows.Next() {
		v := new(pb.ResearchRow)
		var raw []byte
		if e = rows.Scan(&v.Id, &v.StrategyId, &v.VersionId, &v.Status, &v.Progress, &v.ReportReady, &v.Charged, &v.Start, &v.End, &v.Created, &v.Reason, &raw, &v.FilterMode, &v.FilterStart, &v.StageElapsedMs); e != nil {
			return nil, unavailable
		}
		var x *job.Execution
		if len(raw) > 0 {
			if json.Unmarshal(raw, &x) != nil {
				return nil, unavailable
			}
		}
		d := job.Project(v.Status, v.Progress, x)
		v.ErrorCode = d.Code
		v.Differences = logic.PublicDifferences(d.Code, x)
		v.Stage = d.Stage
		v.Retryable = d.Retry
		v.RequiresNewPreview = d.Preview
		v.DiagnosticId = d.ID
		v.QuotaStatus = d.Quota
		if d.Stage == "QUEUED" {
			// Compare completed seconds, using the same sample as the displayed wait.
			if v.StageElapsedMs/1000 > 300 {
				v.Reason = "DISPATCH_DELAYED"
			}
		} else {
			v.StageElapsedMs = d.Elapsed
		}
		v.Progress = d.Progress
		out.Jobs = append(out.Jobs, v)
	}
	if rows.Err() != nil {
		return nil, unavailable
	}
	ids := make([]int64, len(out.Jobs))
	for i, v := range out.Jobs {
		ids[i] = v.Id
	}
	states := logic.QuotaStates(ctx, s.svcCtx.DB, owner, ids)
	for _, v := range out.Jobs {
		if val, ok := states[v.Id]; ok {
			v.QuotaStatus = val
		}
	}
	var active []int64
	for _, j := range out.Jobs {
		switch j.Status {
		case "created", "queued", "running":
			active = append(active, j.Id)
		}
	}
	samples := logic.Scheduling(ctx, s.svcCtx.DB, owner, active)
	for _, j := range out.Jobs {
		j.Scheduling = samples[j.Id]
	}
	return out, nil
}

// Match MCP precision at the private RPC boundary, including explicit zeroes.
func applyResearchOptions(o *pb.ResearchRunOptions, c *job.Config, start, end time.Time, sources map[string]string) (float64, bool) {
	capital := float64(1_000_000)
	if o == nil {
		return capital, true
	}
	if o.Version != 1 || len(o.ProtoReflect().GetUnknown()) != 0 {
		return 0, false
	}
	if o.InitialCapitalFen != nil {
		fen := *o.InitialCapitalFen
		if fen <= 0 || fen > 1e14 {
			return 0, false
		}
		capital = float64(fen) / 100
		sources["capital"] = "options"
	}
	if o.StampDutyMode != nil {
		switch *o.StampDutyMode {
		case "fixed":
			if o.StampDutyPpm == nil {
				return 0, false
			}
		case "historical":
			if o.StampDutyPpm != nil || !job.ValidStampDutyRange(start, end) {
				return 0, false
			}
			c.StampDutyVersion = job.HistoricalStampDutyVersion
			c.StampDutyRate = 0
		default:
			return 0, false
		}
		sources["stamp_duty_mode"] = "options"
		sources["fees"] = "options"
		c.StampDutyMode = *o.StampDutyMode
	} else if o.StampDutyPpm != nil {
		return 0, false
	}
	for _, item := range []struct {
		key      string
		value    *int64
		target   *float64
		scale    float64
		min, max int64
	}{
		{"commission_rate", o.CommissionPpm, &c.CommissionRate, 1e6, 1, 1e6},
		{"min_commission", o.MinCommissionFen, &c.MinCommission, 100, 0, 1e14},
		{"slippage_rate", o.SlippagePpm, &c.SlippageRate, 1e6, 0, 999999},
		{"stamp_duty_rate", o.StampDutyPpm, &c.StampDutyRate, 1e6, 0, 1e6},
	} {
		if item.value == nil {
			continue
		}
		v := *item.value
		if v < item.min || v > item.max {
			return 0, false
		}
		*item.target = float64(v) / item.scale
		sources[item.key] = "options"
		sources["fees"] = "options"
	}
	return capital, len(sources) > 0
}

func historicalDefault(j *job.BacktestJob, mode string, universe []string, adjustment string) bool {
	return mode == "research" && len(universe) == 0 && svc.Adjustment(adjustment) == "none" && j.DataVersion == "tushare-daily-raw-v1"
}

// Rebuild the projection, including excluded stocks, under one market view.
// An unrelated publication must not invalidate an otherwise unchanged input.
func recheckPreview(ctx context.Context, sc *svc.ServiceContext, j *job.BacktestJob) (bool, error) {
	adjustment := sc.Config.MarketData.Adjustment
	if j.Config.DependencyDigest == "" || j.Config.Adjustment != svc.Adjustment(adjustment) {
		return false, nil
	}
	if sc.MarketDataDB == nil {
		return false, unavailable
	}
	view, err := sc.MarketDataDB.BeginTx(ctx, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
	if err != nil {
		return false, err
	}
	defer view.Rollback()
	if ok, e := svc.RecheckExclusions(ctx, view, j); e != nil || !ok {
		return false, e
	}
	candidate := *j
	candidate.Universe = svc.OriginalPool(j)
	if j.Config.ReplayData != nil && j.DailySnapshotID != "" && j.DailySnapshotID != "0" {
		latest, e := ingest.LatestSnapshot(ctx, view, ingest.DailySource)
		if e != nil {
			return false, e
		}
		candidate.DailySnapshotID = strconv.FormatInt(latest, 10)
	}
	r, reason, err := svc.PrepareSnapshot(ctx, view, &candidate, adjustment, sc.IndicatorSource)
	if err != nil || reason != "" || !r.Ready || r.Digest != j.Config.DependencyDigest || fingerprint(candidate.Config.ReplayData) != fingerprint(j.Config.ReplayData) {
		return false, err
	}
	ctx = market.WithFrozenVenues(ctx, j.Config.Sessions)
	cov, err := market.PreviewInView(replaydata.With(ctx, candidate.Config.ReplayData), sc.MarketDataDB, view, svc.Coverage(&candidate), j.Config.Sample == nil)
	if err != nil || cov.Fingerprint != j.Config.CoverageDigest || cov.WarmupStart != j.Config.WarmupStart || fingerprint(cov.SessionsProof) != fingerprint(j.Config.Sessions) {
		return false, err
	}
	if j.Config.Sample == nil {
		return cov.Ready, nil
	}
	effective, sample, why := svc.FilterSample(candidate.Universe, cov)
	return why == "" && fingerprint(effective) == fingerprint(j.Universe) && fingerprint(sample) == fingerprint(j.Config.Sample), nil
}
