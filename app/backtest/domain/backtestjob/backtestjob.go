// Package backtestjob defines the BacktestJob aggregate.
//
// BacktestJob owns the lifecycle (Created/Queued/Running/.../Completed)
// and the immutable Config that determines deterministic replay. The
// aggregate is intentionally small: heavy state (positions, trades,
// reports) lives in sibling aggregates referenced by JobID, and a
// BacktestJob row never mutates after the job reaches a terminal status.
package backtestjob

import (
	"context"
	"time"

	bterr "github.com/agoXQ/QuantLab/app/backtest/domain/errors"
	"github.com/agoXQ/QuantLab/app/backtest/domain/valueobject"
	"github.com/agoXQ/QuantLab/pkg/replaydata"
	"github.com/agoXQ/QuantLab/pkg/tradingplan"
)

// ExecutionPlan captures server-verified dependencies for a locked strategy.
type ExecutionPlan struct {
	Version            int
	Analysis           string
	Fields, References []string
	History, Sessions  bool
	FilterBars         int `json:",omitempty"`
}

// BacktestJob is the aggregate root for one configured backtest run.
type BacktestJob struct {
	SectionSource any            `json:"-"`
	Execution     *ExecutionPlan `json:"-"`

	Generation        int64                 `json:"-"`
	ReplayMigration   *ReplayMigration      `json:"replay_migration,omitempty"`
	IndicatorRevision string                `json:"indicator_revision,omitempty"`
	DailySnapshotID   string                `json:"daily_snapshot_id,omitempty"`
	AccountSnapshotID string                `json:"account_snapshot_id,omitempty"`
	ID                int64                 `json:"id"`
	UserID            int64                 `json:"user_id,omitempty"`
	StrategyID        int64                 `json:"strategy_id,omitempty"`
	VersionID         int64                 `json:"version_id,omitempty"`
	Name              string                `json:"name,omitempty"`
	FormulaProfile    string                `json:"formula_profile"`
	Formula           string                `json:"formula"`
	Universe          []string              `json:"universe"`
	Benchmark         string                `json:"benchmark,omitempty"`
	DataVersion       string                `json:"data_version,omitempty"`
	InitialCapital    float64               `json:"initial_capital"`
	Range             valueobject.DateRange `json:"range"`
	Config            Config                `json:"config"`
	Status            valueobject.JobStatus `json:"status"`
	ErrorMessage      string                `json:"error_message,omitempty"`
	// Progress is a coarse 0.0-1.0 indicator of replay completion. The
	// engine writes it periodically while iterating the calendar so the
	// HTTP /:id/status endpoint can show a progress bar without forcing
	// the runner into a per-bar I/O loop. Values outside [0,1] are
	// clamped on read so a stale row never breaks the projection.
	Progress   float64    `json:"progress"`
	CreatedAt  time.Time  `json:"created_at"`
	StartedAt  *time.Time `json:"started_at,omitempty"`
	FinishedAt *time.Time `json:"finished_at,omitempty"`
}

// Config bundles the parameters that determine the execution environment.
//
// All fields are read-only after the job is queued; they are bundled with
// the aggregate root rather than promoted to a sibling because they are
// always loaded together and never mutated independently.
type Config struct {
	Evidence           *ReportEvidence                `json:"evidence_v1,omitempty"`
	FilterBars         int                            `json:"filter_bars,omitempty"`
	FilterMode         string                         `json:"filter_mode,omitempty"`
	FilterStart        string                         `json:"filter_start,omitempty"`
	SettlementVersion  string                         `json:"settlement_version,omitempty"`
	SnapshotID         string                         `json:"snapshot_id,omitempty"`
	RetryOfJobID       int64                          `json:"retry_of_job_id,omitempty"`
	SnapshotFormat     int                            `json:"snapshot_format,omitempty"`
	Execution          *Execution                     `json:"execution,omitempty"`
	ComparisonProof    string                         `json:"comparison_proof_v1,omitempty"`
	RequiredBars       int                            `json:"required_bars,omitempty"`
	Sessions           *replaydata.Sessions           `json:"verified_sessions,omitempty"`
	ResearchIndex      bool                           `json:"research_index,omitempty"`
	BacktestExclusion  *BacktestExclusion             `json:"backtest_exclusion,omitempty"`
	Sample             *SampleSelection               `json:"sample_selection,omitempty"`
	ReplayData         *replaydata.Snapshot           `json:"replay_data,omitempty"`
	WarmupStart        string                         `json:"warmup_start,omitempty"`
	Adjustment         string                         `json:"adjustment,omitempty"`
	DependencyDigest   string                         `json:"dependency_digest,omitempty"`
	CoverageDigest     string                         `json:"coverage_digest,omitempty"`
	RequiresAmount     bool                           `json:"requires_amount,omitempty"`
	DecisionPolicy     *DecisionPolicy                `json:"decision_policy,omitempty"`
	CommissionRate     float64                        `json:"commission_rate"`
	SlippageRate       float64                        `json:"slippage_rate"`
	StampDutyMode      string                         `json:"stamp_duty_mode,omitempty"`
	StampDutyVersion   string                         `json:"stamp_duty_version,omitempty"`
	StampDutyRate      float64                        `json:"stamp_duty_rate"`
	MinCommission      float64                        `json:"min_commission"`
	MaxPositionCount   int                            `json:"max_position_count"`
	RebalanceFrequency valueobject.RebalanceFrequency `json:"rebalance_frequency"`
	LookbackBars       int                            `json:"lookback_bars"`
	ExecutionMode      valueobject.ExecutionMode      `json:"execution_mode"`
	BuyRule            string                         `json:"buy_rule,omitempty"`
	SellRule           string                         `json:"sell_rule,omitempty"`
	RiskRule           string                         `json:"risk_rule,omitempty"`
	PositionRule       string                         `json:"position_rule,omitempty"`
	RebalanceRule      string                         `json:"rebalance_rule,omitempty"`
	TradingPlan        *tradingplan.Plan              `json:"trading_plan,omitempty"`
	RankingRule        string                         `json:"ranking_rule,omitempty"`
}

// DefaultConfig returns a sensible A-share defaults bundle. Callers may
// override any field; missing fields are filled in by Normalize.
func DefaultConfig() Config {
	return Config{
		CommissionRate:     0.0003, // 万三
		SlippageRate:       0.001,  // 0.1%
		StampDutyRate:      0.001,  // 千一，仅卖出
		MinCommission:      5.0,
		MaxPositionCount:   20,
		RebalanceFrequency: valueobject.RebalanceDaily,
		LookbackBars:       60,
		ExecutionMode:      valueobject.ExecutionModeTrading,
	}
}

// Normalize fills in defaults for any fields left at the zero value. It is
// safe to call repeatedly.
func (c *Config) Normalize() {
	def := DefaultConfig()
	c.normalizePolicy()
	if c.CommissionRate <= 0 {
		c.CommissionRate = def.CommissionRate
	}
	if c.SlippageRate < 0 {
		c.SlippageRate = def.SlippageRate
	}
	if c.StampDutyRate < 0 {
		c.StampDutyRate = def.StampDutyRate
	}
	if c.MinCommission < 0 {
		c.MinCommission = def.MinCommission
	}
	if c.MaxPositionCount <= 0 {
		c.MaxPositionCount = def.MaxPositionCount
	}
	if !c.RebalanceFrequency.IsValid() {
		c.RebalanceFrequency = def.RebalanceFrequency
	}
	if !c.ExecutionMode.IsValid() {
		c.ExecutionMode = def.ExecutionMode
	}
	if c.LookbackBars <= 0 {
		c.LookbackBars = def.LookbackBars
	}
}

// Validate runs structural and business-rule checks on the job.
func (j *BacktestJob) Validate() error {
	if j == nil {
		return bterr.ErrInvalidJob
	}
	if !j.Config.ValidPolicy() || !j.Config.validDuty(j.Range.Start, j.Range.End) {
		return bterr.ErrInvalidConfig
	}
	if j.Formula == "" {
		return bterr.ErrInvalidFormula
	}
	if len(j.Universe) == 0 {
		return bterr.ErrInvalidUniverse
	}
	if err := j.Range.Validate(); err != nil {
		return bterr.ErrInvalidDateRange
	}
	if j.InitialCapital <= 0 {
		return bterr.ErrInvalidInitialCapital
	}
	if j.Config.RebalanceFrequency != "" && !j.Config.RebalanceFrequency.IsValid() {
		return bterr.ErrInvalidRebalanceFreq
	}
	if j.Config.ExecutionMode != "" && !j.Config.ExecutionMode.IsValid() {
		return bterr.ErrInvalidConfig
	}
	return nil
}

// MarkQueued transitions the job into QUEUED. The transition is valid from
// CREATED (fresh job), QUEUED (idempotent submit), FAILED, or CANCELLED
// (manual retry). COMPLETED jobs stay immutable; callers should create a
// fresh backtest when comparing against a successful historical run.
func (j *BacktestJob) MarkQueued(now time.Time) error {
	switch j.Status {
	case valueobject.JobStatusCreated, valueobject.JobStatusQueued,
		valueobject.JobStatusFailed, valueobject.JobStatusCancelled:
		j.Status = valueobject.JobStatusQueued
		j.ErrorMessage = ""
		// StartedAt / FinishedAt are reset so a re-queued job does not
		// inherit timestamps or progress from a previous attempt.
		j.StartedAt = nil
		j.FinishedAt = nil
		j.Progress = 0
		_ = now
		return nil
	default:
		return bterr.ErrInvalidStateTransition
	}
}

// MarkCancelled transitions the job into CANCELLED. Cancellation is only
// allowed before completion: CREATED, QUEUED, RUNNING. Terminal jobs are
// rejected with ErrJobNotCancellable so the caller can distinguish a
// state-machine refusal from a missing-job 404.
func (j *BacktestJob) MarkCancelled(now time.Time, reason string) error {
	switch j.Status {
	case valueobject.JobStatusCreated, valueobject.JobStatusQueued, valueobject.JobStatusRunning:
		j.Status = valueobject.JobStatusCancelled
		j.ErrorMessage = reason
		t := now
		j.FinishedAt = &t
		return nil
	default:
		return bterr.ErrJobNotCancellable
	}
}

// MarkRunning transitions the job into RUNNING. Returns an error if the
// current status is incompatible with that move.
func (j *BacktestJob) MarkRunning(now time.Time) error {
	switch j.Status {
	case valueobject.JobStatusCreated, valueobject.JobStatusQueued:
		j.Status = valueobject.JobStatusRunning
		t := now
		j.StartedAt = &t
		return nil
	default:
		return bterr.ErrInvalidStateTransition
	}
}

// MarkCompleted transitions the job into COMPLETED.
func (j *BacktestJob) MarkCompleted(now time.Time) error {
	if j.Status != valueobject.JobStatusRunning {
		return bterr.ErrInvalidStateTransition
	}
	j.Status = valueobject.JobStatusCompleted
	t := now
	j.FinishedAt = &t
	return nil
}

// MarkFailed transitions the job into FAILED with the given reason.
func (j *BacktestJob) MarkFailed(now time.Time, reason string) error {
	if j.Status.IsTerminal() {
		return bterr.ErrInvalidStateTransition
	}
	j.Status = valueobject.JobStatusFailed
	j.ErrorMessage = reason
	t := now
	j.FinishedAt = &t
	return nil
}

// Repository persists BacktestJob aggregates.
type Repository interface {
	Hide(ctx context.Context, id, owner int64) error
	Create(ctx context.Context, job *BacktestJob) error
	Update(ctx context.Context, job *BacktestJob) error
	Get(ctx context.Context, id int64) (*BacktestJob, error)
	List(ctx context.Context, q ListQuery) ([]*BacktestJob, error)
	Count(ctx context.Context, q ListQuery) (int64, error)
}

// DashboardMetricsRepository provides platform-wide counts without paging.
type DashboardMetricsRepository interface {
	DashboardMetrics(ctx context.Context, activeSince, todayStart, tomorrowStart time.Time) (activeStrategies, todayBacktests int64, err error)
}

// ListQuery is a coarse filter used by the API list endpoint.
type ListQuery struct {
	VisibleOnly    bool
	OwnerOnly      bool
	BeforeID       int64
	ExecutableOnly bool
	UserID         int64
	StrategyID     int64
	VersionID      int64
	Status         valueobject.JobStatus
	Limit          int
}
