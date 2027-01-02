// Package backtest is the application layer for the Backtest Engine. It
// wires the executor (Formula Engine adapter), the matching engine, the
// portfolio/report repositories, and the event publisher into a small set
// of use cases: create a job, run it synchronously (MVP), and read the
// resulting trades / positions / report.
package backtest

import (
	"context"
	"fmt"
	"github.com/agoXQ/QuantLab/app/formula/research"
	"math"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/agoXQ/QuantLab/app/backtest/domain/backtestjob"
	bterr "github.com/agoXQ/QuantLab/app/backtest/domain/errors"
	domevent "github.com/agoXQ/QuantLab/app/backtest/domain/event"
	domexec "github.com/agoXQ/QuantLab/app/backtest/domain/executor"
	domexplain "github.com/agoXQ/QuantLab/app/backtest/domain/explain"
	dommarket "github.com/agoXQ/QuantLab/app/backtest/domain/marketdata"
	dommatch "github.com/agoXQ/QuantLab/app/backtest/domain/matching"
	domorder "github.com/agoXQ/QuantLab/app/backtest/domain/order"
	domportfolio "github.com/agoXQ/QuantLab/app/backtest/domain/portfolio"
	domqueue "github.com/agoXQ/QuantLab/app/backtest/domain/queue"
	domreport "github.com/agoXQ/QuantLab/app/backtest/domain/report"
	domsecurity "github.com/agoXQ/QuantLab/app/backtest/domain/security"
	domtrade "github.com/agoXQ/QuantLab/app/backtest/domain/trade"
	"github.com/agoXQ/QuantLab/app/backtest/domain/valueobject"
	"github.com/agoXQ/QuantLab/app/formula/application/tradingrules"
	"github.com/agoXQ/QuantLab/pkg/formulaprofile"
	"github.com/google/uuid"
)

// Service is the application-level interface for the Backtest Engine.
type Service interface {
	Hide(ctx context.Context, id, owner int64) error
	Create(ctx context.Context, req CreateBacktestRequest) (*CreateBacktestResult, error)
	// Run executes the job synchronously in the calling goroutine. It is
	// kept for the inline ?run=true / ?wait=true paths and the e2e
	// regression harness; production traffic should go through Submit.
	Run(ctx context.Context, jobID int64) (*RunResult, error)
	// Submit transitions the job into QUEUED and hands it to the queue
	// port. It returns immediately; workers pick the job up asynchronously
	// and call RunQueued. Returns ErrQueueUnavailable when no queue is
	// configured (in-memory dev binary without async wiring).
	Submit(ctx context.Context, jobID int64) (*backtestjob.BacktestJob, error)
	// Cancel requests termination of a non-terminal job. Jobs already
	// running are flipped to CANCELLED in the repository; the worker
	// observes that on its next status read and stops.
	Cancel(ctx context.Context, jobID int64, reason string) (*backtestjob.BacktestJob, error)
	Retry(ctx context.Context, jobID int64) (*backtestjob.BacktestJob, error)
	// RunQueued is the worker callback. It mirrors Run but does not
	// surface a RunResult (the worker has nowhere to send it) and writes
	// the failure reason back to ErrorMessage on the job row.
	RunQueued(ctx context.Context, jobID int64) error
	Get(ctx context.Context, jobID int64) (*backtestjob.BacktestJob, error)
	List(ctx context.Context, q ListJobsQuery) ([]*backtestjob.BacktestJob, error)
	Count(ctx context.Context, q ListJobsQuery) (int64, error)
	GetReport(ctx context.Context, jobID int64) (*domreport.PerformanceReport, error)
	GetOrders(ctx context.Context, jobID int64) ([]*domorder.Order, error)
	GetTrades(ctx context.Context, jobID int64) ([]*domtrade.Trade, error)
	GetSnapshots(ctx context.Context, jobID int64) ([]domportfolio.Snapshot, error)
	GetExplanations(ctx context.Context, jobID int64, limit int) ([]domexplain.DailyLog, error)
	// Reconcile recovers from an ungraceful shutdown. See reconcile.go
	// for the precise behaviour.
	Reconcile(ctx context.Context) (ReconcileResult, error)
}

// Dependencies bundles the ports the service needs.
type Dependencies struct {
	// CreateVerified binds market evidence and persists the job atomically.
	CreateVerified    func(context.Context, *backtestjob.BacktestJob) error
	OpenFrozen        func(context.Context, *backtestjob.BacktestJob) (dommarket.Provider, error)
	VerifyAccount     func(context.Context, *backtestjob.BacktestJob) error
	PinDelistings     func(context.Context, *backtestjob.BacktestJob) error
	VerifyCoverage    func(context.Context, *backtestjob.BacktestJob) error
	IndicatorVersions interface {
		LatestIndicatorRevision(context.Context) (string, error)
	}
	DailySnapshots interface {
		LatestDailySnapshot(context.Context) (string, error)
	}
	AccountSnapshots interface {
		LatestAccountSnapshot(context.Context, int64) (string, error)
	}
	MarketVersions interface {
		LatestDataVersion(context.Context) (string, error)
	}
	Jobs       backtestjob.Repository
	Orders     domorder.Repository
	Trades     domtrade.Repository
	Portfolios domportfolio.Repository
	Reports    domreport.Repository
	Explains   domexplain.Repository
	Executor   domexec.StrategyExecutor
	Matching   dommatch.Engine
	MarketData dommarket.Provider
	Securities domsecurity.Source
	Publisher  domevent.Publisher
	// Queue is the asynchronous transport for queued jobs. It is
	// optional; when nil, Submit returns ErrQueueUnavailable so callers
	// fall back to the synchronous Run path.
	Queue domqueue.Queue
	Clock func() time.Time
}

type service struct {
	signals signalCache
	deps    Dependencies
	runMu   sync.Mutex
	active  map[int64]activeRun
}

type activeRun struct {
	ctx    context.Context
	cancel context.CancelCauseFunc
	done   chan struct{}
}

// NewService builds the default application service.
//
// All ports are required except Publisher (events become no-ops when nil)
// and Clock (defaults to time.Now). The constructor does not run the
// dependency check; missing ports surface as nil-deref at the use-case
// boundary, matching the pattern used by Market Data.
func NewService(deps Dependencies) Service {
	if deps.Clock == nil {
		deps.Clock = time.Now
	}
	return &service{deps: deps, active: make(map[int64]activeRun)}
}

// Create persists a new BacktestJob in the CREATED state.
func (s *service) Create(ctx context.Context, req CreateBacktestRequest) (*CreateBacktestResult, error) {
	job, err := s.ResolveInputs(ctx, req)
	if err != nil {
		return nil, err
	}
	requireSnapshot, err := checkAdmission(ctx, job)
	if err != nil {
		return nil, err
	}
	if requireSnapshot {
		if s.deps.CreateVerified == nil {
			return nil, bterr.Newf(bterr.ErrInvalidFormula.Code, "DEPENDENCY_UNVERIFIED 策略所需行情暂不可用")
		}
		if err := s.deps.CreateVerified(ctx, job); err != nil {
			return nil, err
		}
	} else {
		if s.deps.PinDelistings != nil {
			if err := s.deps.PinDelistings(ctx, job); err != nil {
				return nil, err
			}
		}
		if err := s.deps.Jobs.Create(ctx, job); err != nil {
			return nil, err
		}
	}
	s.publish(ctx, domevent.EventBacktestCreated, job.ID, domevent.BacktestCreatedPayload{
		JobID:      job.ID,
		UserID:     job.UserID,
		StrategyID: job.StrategyID,
		Formula:    job.Formula,
	})
	return &CreateBacktestResult{Job: job}, nil
}

func (s *service) resolveUniverse(ctx context.Context, requested []string) ([]string, error) {
	if universe := normaliseUniverse(requested); len(universe) > 0 {
		return universe, nil
	}
	if len(requested) > 0 {
		return nil, bterr.ErrInvalidUniverse
	}
	if s.deps.Securities == nil {
		return nil, bterr.ErrInvalidJob
	}
	const pageSize = 500
	query := domsecurity.Query{
		Market:    "CN",
		AssetType: "STOCK",
		Status:    "LISTED",
		Limit:     pageSize,
	}
	universe := make([]string, 0, pageSize)
	for {
		codes, next, err := s.deps.Securities.ListCodes(ctx, query)
		if err != nil {
			return nil, fmt.Errorf("load default universe: %w", err)
		}
		universe = append(universe, codes...)
		if next == "" {
			break
		}
		query.Cursor = next
	}
	return normaliseUniverse(universe), nil
}

// Get returns the job by ID.
func (s *service) Get(ctx context.Context, jobID int64) (*backtestjob.BacktestJob, error) {
	if jobID <= 0 {
		return nil, bterr.ErrInvalidJob
	}
	return s.deps.Jobs.Get(ctx, jobID)
}

// List returns jobs filtered by the query.
func (s *service) List(ctx context.Context, q ListJobsQuery) ([]*backtestjob.BacktestJob, error) {
	limit := q.Limit
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	return s.deps.Jobs.List(ctx, backtestjob.ListQuery{VisibleOnly: q.VisibleOnly, BeforeID: q.BeforeID, OwnerOnly: q.OwnerOnly,
		UserID:     q.UserID,
		StrategyID: q.StrategyID,
		VersionID:  q.VersionID,
		Status:     q.Status,
		Limit:      limit,
	})
}

// Count returns an exact source-of-truth total for a filtered job set.
// Unlike List it is not capped by the API page size.
func (s *service) Count(ctx context.Context, q ListJobsQuery) (int64, error) {
	return s.deps.Jobs.Count(ctx, backtestjob.ListQuery{VisibleOnly: q.VisibleOnly,
		UserID:     q.UserID,
		StrategyID: q.StrategyID,
		VersionID:  q.VersionID,
		Status:     q.Status,
	})
}

// GetReport returns the performance report for a finished job.
func (s *service) GetReport(ctx context.Context, jobID int64) (*domreport.PerformanceReport, error) {
	if jobID <= 0 {
		return nil, bterr.ErrInvalidJob
	}
	return s.deps.Reports.Get(ctx, jobID)
}

// GetTrades returns the trades produced by a job.
func (s *service) GetOrders(ctx context.Context, jobID int64) ([]*domorder.Order, error) {
	if jobID <= 0 {
		return nil, bterr.ErrInvalidJob
	}
	return s.deps.Orders.ListByJob(ctx, jobID)
}

// GetTrades returns the trades produced by a job.
func (s *service) GetTrades(ctx context.Context, jobID int64) ([]*domtrade.Trade, error) {
	if jobID <= 0 {
		return nil, bterr.ErrInvalidJob
	}
	return s.deps.Trades.ListByJob(ctx, jobID)
}

// GetSnapshots returns the portfolio snapshots produced by a job.
func (s *service) GetSnapshots(ctx context.Context, jobID int64) ([]domportfolio.Snapshot, error) {
	if jobID <= 0 {
		return nil, bterr.ErrInvalidJob
	}
	return s.deps.Portfolios.ListSnapshots(ctx, jobID)
}

func (s *service) GetExplanations(ctx context.Context, jobID int64, limit int) ([]domexplain.DailyLog, error) {
	if jobID <= 0 {
		return nil, bterr.ErrInvalidJob
	}
	if s.deps.Explains == nil {
		return []domexplain.DailyLog{}, nil
	}
	return s.deps.Explains.ListByJob(ctx, jobID, limit)
}

// publish is a forgiving wrapper around the event publisher: missing
// publishers and publish errors degrade to logs because the MVP value chain
// must work even when Kafka is offline.
func (s *service) publish(ctx context.Context, t domevent.EventType, jobID int64, payload any) {
	if s.deps.Publisher == nil {
		return
	}
	_ = s.deps.Publisher.Publish(ctx, domevent.Event{
		EventID:       uuid.NewString(),
		EventType:     t,
		EventVersion:  domevent.EventVersionV1,
		OccurredAt:    s.deps.Clock(),
		AggregateType: domevent.AggregateTypeBacktest,
		AggregateID:   fmt.Sprintf("%d", jobID),
		Producer:      domevent.ProducerBacktest,
		Payload:       payload,
	})
}

// normaliseUniverse trims, deduplicates, and sorts the universe so the
// engine produces deterministic output regardless of caller ordering.
func normaliseUniverse(in []string) []string {
	seen := make(map[string]struct{}, len(in))
	out := make([]string, 0, len(in))
	for _, code := range in {
		c := strings.TrimSpace(code)
		if c == "" {
			continue
		}
		if _, ok := seen[c]; ok {
			continue
		}
		seen[c] = struct{}{}
		out = append(out, c)
	}
	sort.Strings(out)
	return out
}

// ResolveInputs freezes the same normalized configuration and universe used by Create.
func (s *service) ResolveInputs(ctx context.Context, req CreateBacktestRequest) (*backtestjob.BacktestJob, error) {
	if req.UserID <= 0 {
		return nil, bterr.ErrInvalidJob
	}
	universe, err := s.resolveUniverse(ctx, req.Universe)
	if err != nil {
		return nil, err
	}
	profile, err := formulaprofile.Parse(req.FormulaProfile)
	if err != nil {
		return nil, err
	}
	cfg := req.Config
	if cfg.MaxPositionCount < 0 {
		return nil, bterr.ErrInvalidJob
	}
	if math.IsInf(req.InitialCapital, 0) || math.IsNaN(req.InitialCapital) {
		return nil, bterr.ErrInvalidInitialCapital
	}
	cfg.SettlementVersion = "cash_v1"
	cfg.BacktestExclusion = nil
	cfg.Sample = nil // Only the signed preflight can narrow a frozen pool.
	cfg.Sessions = nil
	cfg.Evidence = nil
	cfg.ResearchIndex = false
	cfg.FilterMode, cfg.FilterStart = "", ""
	cfg.FilterBars = 0
	cfg.ReplayData = nil // Only the signed server preflight may attach historical evidence.
	cfg.Normalize()

	job := &backtestjob.BacktestJob{
		UserID:         req.UserID,
		StrategyID:     req.StrategyID,
		VersionID:      req.VersionID,
		Name:           strings.TrimSpace(req.Name),
		Formula:        strings.TrimSpace(req.Formula),
		FormulaProfile: string(profile),
		Universe:       universe,
		Benchmark:      strings.TrimSpace(req.Benchmark),
		DataVersion:    strings.TrimSpace(req.DataVersion),
		InitialCapital: req.InitialCapital,
		Range:          req.Range,
		Config:         cfg,
		Status:         valueobject.JobStatusCreated,
		CreatedAt:      s.deps.Clock(),
	}
	if err := tradingrules.CheckRules(job.Formula, cfg.RankingRule, cfg.BuyRule, cfg.SellRule, cfg.RiskRule, cfg.PositionRule, cfg.RebalanceRule, cfg.TradingPlan); err != nil {
		return nil, err
	}
	if err := job.Validate(); err != nil {
		return nil, err
	}
	if profile == formulaprofile.TDXDailyV1 && job.DataVersion == "" && s.deps.MarketVersions != nil {
		job.DataVersion, err = s.deps.MarketVersions.LatestDataVersion(ctx)
		if err != nil {
			return nil, fmt.Errorf("pin backtest price version: %w", err)
		}
	}
	if profile == formulaprofile.TDXDailyV1 && s.deps.DailySnapshots != nil {
		job.DailySnapshotID, err = s.deps.DailySnapshots.LatestDailySnapshot(ctx)
		if err != nil {
			return nil, fmt.Errorf("pin backtest daily data: %w", err)
		}
	}
	if profile == formulaprofile.TDXDailyV1 && job.UserID > 0 && s.deps.AccountSnapshots != nil {
		job.AccountSnapshotID, err = s.deps.AccountSnapshots.LatestAccountSnapshot(ctx, job.UserID)
		if err != nil {
			return nil, fmt.Errorf("pin backtest account data: %w", err)
		}
	}
	if profile == formulaprofile.TDXDailyV1 && s.deps.IndicatorVersions != nil {
		job.IndicatorRevision, err = s.deps.IndicatorVersions.LatestIndicatorRevision(ctx)
		if err != nil {
			return nil, fmt.Errorf("pin backtest indicator library: %w", err)
		}
	}
	return job, nil
}

func (s *service) Hide(ctx context.Context, id, owner int64) error {
	if id <= 0 || owner <= 0 {
		return bterr.ErrInvalidJob
	}
	return s.deps.Jobs.Hide(ctx, id, owner)
}

// Direct and automatic creates do not pass through signed research preview.
func checkAdmission(ctx context.Context, j *backtestjob.BacktestJob) (bool, error) {
	c := j.Config
	rules := research.Rules(j.Formula, c.BuyRule, c.SellRule, c.RiskRule, c.RebalanceRule, c.PositionRule, c.RankingRule, c.TradingPlan)
	r := research.AnalyzeThrough(ctx, j.FormulaProfile, rules, j.Range.End)
	for _, issue := range r.Issues {
		if issue.Deferred {
			return false, bterr.Newf(bterr.ErrInvalidFormula.Code, "DEPENDENCY_UNVERIFIED %s %s %s", issue.Rule, issue.Function, issue.Detail)
		}
	}
	return r.RunFilter || len(r.References) > 0, nil
}
func recheckUnfrozen(ctx context.Context, j *backtestjob.BacktestJob) error {
	if j.Config.SnapshotFormat != 0 || j.Config.SnapshotID != "" {
		return nil
	}
	_, err := checkAdmission(ctx, j)
	return err
}
