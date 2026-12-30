package backtest

import (
	"container/heap"
	"context"
	"errors"
	"fmt"
	"log"
	"math"
	"sort"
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
	domtrade "github.com/agoXQ/QuantLab/app/backtest/domain/trade"
	"github.com/agoXQ/QuantLab/app/backtest/domain/valueobject"
	"github.com/agoXQ/QuantLab/app/formula/domain/trading"
	"github.com/agoXQ/QuantLab/pkg/formulaprofile"
	"github.com/agoXQ/QuantLab/pkg/replaydata"
	"github.com/agoXQ/QuantLab/pkg/replaymetrics"
	"github.com/google/uuid"
)

// Run executes the job synchronously in the calling goroutine. The
// inline ?run=true HTTP path and the e2e regression harness rely on this
// shape so they can return a job + report in one round trip; production
// traffic should go through Submit and let the worker pool drive
// execution. Both paths share executeJob below.
func (s *service) Run(ctx context.Context, jobID int64) (*RunResult, error) {
	job, err := s.deps.Jobs.Get(ctx, jobID)
	if err != nil {
		return nil, err
	}
	if _, err := formulaprofile.Parse(string(formulaprofile.StoredSource(job.FormulaProfile))); err != nil {
		return nil, err
	}
	if job.Status.IsTerminal() {
		// A terminal job is replayable only by re-creating it; surfacing
		// the existing artefacts keeps the API idempotent without
		// recomputing.
		return s.collectRunResult(ctx, job)
	}
	if job.ReplayMigration != nil && job.ReplayMigration.TargetJobID == job.ID {
		return nil, bterr.ErrInvalidStateTransition
	}
	result, runErr := s.executeJob(ctx, job)
	if runErr != nil {
		return nil, runErr
	}
	return result, nil
}

// Submit transitions the job into QUEUED and hands it off to the queue.
// The job stays in QUEUED until a worker picks it up; the HTTP layer
// returns a 202 with the job snapshot so the caller can poll status.
func (s *service) Submit(ctx context.Context, jobID int64) (*backtestjob.BacktestJob, error) {
	if s.deps.Queue == nil {
		return nil, bterr.ErrQueueUnavailable
	}
	job, err := s.deps.Jobs.Get(ctx, jobID)
	if err != nil {
		return nil, err
	}
	if _, err := formulaprofile.Parse(string(formulaprofile.StoredSource(job.FormulaProfile))); err != nil {
		return nil, err
	}
	if job.Status.IsTerminal() {
		// Re-submitting a finished or cancelled job is a 409 Conflict;
		// callers should clone the job instead.
		return nil, bterr.ErrJobAlreadyTerminal
	}
	if err := recheckUnfrozen(ctx, job); err != nil {
		return nil, err
	}
	if err := job.MarkQueued(s.deps.Clock()); err != nil {
		return nil, err
	}
	if err := s.deps.Jobs.Update(ctx, job); err != nil {
		return nil, err
	}
	if job.ReplayMigration != nil && job.ReplayMigration.TargetJobID == job.ID {
		return job, nil
	}
	if err := s.deps.Queue.Enqueue(ctx, domqueue.Job{ID: job.ID}); err != nil {
		// Roll back the QUEUED transition so the job does not sit there
		// forever when the queue refused the handoff. We mark it FAILED
		// and surface the original error to the caller.
		_ = job.MarkFailed(s.deps.Clock(), "enqueue failed: "+err.Error())
		_ = s.deps.Jobs.Update(ctx, job)
		return nil, err
	}
	s.publish(ctx, domevent.EventBacktestQueued, job.ID, domevent.BacktestQueuedPayload{JobID: job.ID})
	return job, nil
}

// Retry resets a terminal non-completed job and submits it again. Completed
// jobs are immutable; callers should create a fresh backtest if they want to
// compare a new run against a previous successful result.
func (s *service) Retry(ctx context.Context, jobID int64) (*backtestjob.BacktestJob, error) {
	job, err := s.deps.Jobs.Get(ctx, jobID)
	if err != nil {
		return nil, err
	}
	if _, err := formulaprofile.Parse(string(formulaprofile.StoredSource(job.FormulaProfile))); err != nil {
		return nil, err
	}
	switch job.Status {
	case valueobject.JobStatusFailed, valueobject.JobStatusCancelled:
		if job.ErrorMessage == backtestjob.DelistedHolding {
			return nil, backtestjob.ErrDelistedHolding
		}
		if err := recheckUnfrozen(ctx, job); err != nil {
			return nil, err
		}
		if err := job.MarkQueued(s.deps.Clock()); err != nil {
			return nil, err
		}
		if err := s.deps.Jobs.Update(ctx, job); err != nil {
			return nil, err
		}
		if s.deps.Queue == nil {
			return nil, bterr.ErrQueueUnavailable
		}
		if job.ReplayMigration != nil && job.ReplayMigration.TargetJobID == job.ID {
			return job, nil
		}
		if err := s.deps.Queue.Enqueue(ctx, domqueue.Job{ID: job.ID}); err != nil {
			_ = job.MarkFailed(s.deps.Clock(), "enqueue failed: "+err.Error())
			_ = s.deps.Jobs.Update(ctx, job)
			return nil, err
		}
		s.publish(ctx, domevent.EventBacktestQueued, job.ID, domevent.BacktestQueuedPayload{JobID: job.ID})
		return job, nil
	case valueobject.JobStatusCreated, valueobject.JobStatusQueued:
		return s.Submit(ctx, jobID)
	default:
		return nil, bterr.ErrInvalidStateTransition
	}
}

// Cancel persists the operator decision before interrupting in-flight work.
func (s *service) Cancel(ctx context.Context, jobID int64, reason string) (*backtestjob.BacktestJob, error) {
	job, err := s.cancelJob(ctx, jobID, reason)
	if err != nil {
		return nil, err
	}
	s.publish(ctx, domevent.EventBacktestCancelled, job.ID, domevent.BacktestCancelledPayload{
		JobID:  job.ID,
		Reason: reason,
	})
	return job, nil
}

func (s *service) cancelJob(ctx context.Context, jobID int64, reason string) (*backtestjob.BacktestJob, error) {
	s.runMu.Lock()
	defer s.runMu.Unlock()
	job, err := s.deps.Jobs.Get(ctx, jobID)
	if err != nil {
		return nil, err
	}
	if _, err := formulaprofile.Parse(string(formulaprofile.StoredSource(job.FormulaProfile))); err != nil {
		return nil, err
	}
	if err := job.MarkCancelled(s.deps.Clock(), reason); err != nil {
		return nil, err
	}
	if err := s.deps.Jobs.Update(ctx, job); err != nil {
		return nil, err
	}
	if run, active := s.active[jobID]; active {
		run.cancel(errJobCancelled)
	}
	return job, nil
}

// RunQueued is the worker entry point. It re-checks the latest status
// (so a Cancel that landed after enqueue is honoured), then runs the
// same executeJob helper Run uses. Failures are captured on the job row
// rather than returned upstream because the worker has nowhere to send
// them.
func (s *service) RunQueued(ctx context.Context, jobID int64) error {
	job, err := s.deps.Jobs.Get(ctx, jobID)
	if err != nil {
		return err
	}
	if job.ReplayMigration != nil && job.ReplayMigration.TargetJobID == jobID {
		if source, ok := s.deps.Jobs.(interface {
			ProcessQueuedReplay(context.Context, int64, func(context.Context, int64) error) error
		}); ok {
			return source.ProcessQueuedReplay(ctx, jobID, func(ctx context.Context, id int64) error {
				_, err := s.executeJob(ctx, job)
				if errors.Is(err, errJobCancelled) {
					return nil
				}
				return err
			})
		}
	}
	if job.Status.IsTerminal() {
		// Cancelled or already completed (duplicate delivery): nothing
		// to do, log via the publisher / caller.
		return nil
	}
	if _, err := s.executeJob(ctx, job); err != nil && !errors.Is(err, errJobCancelled) {
		return err
	}
	return nil
}

// executeJob is the shared body for synchronous Run and async RunQueued.
// It owns the state-machine writes (MarkRunning -> MarkCompleted /
// MarkFailed) and the matching events so callers do not have to.
func (s *service) executeJob(ctx context.Context, requested *backtestjob.BacktestJob) (*RunResult, error) {
	job, run, err := s.startRun(ctx, requested.ID)
	if err != nil {
		return nil, err
	}
	defer s.closeRun(job.ID, run)
	defer domqueue.Claimed(ctx)()
	s.publish(ctx, domevent.EventBacktestStarted, job.ID, domevent.BacktestStartedPayload{JobID: job.ID})

	s.phase(ctx, job, "PRE_RUN_VERIFICATION")
	outputCtx := run.ctx
	var cleanup func()
	store, transactional := s.deps.Jobs.(interface {
		BeginOutput(context.Context, *backtestjob.BacktestJob) (context.Context, func(), error)
	})
	if job.Generation > 0 || (transactional && job.Config.SettlementVersion == domportfolio.CashVersion) {
		if !transactional {
			return nil, bterr.ErrInvalidStateTransition
		}
		outputCtx, cleanup, err = store.BeginOutput(run.ctx, job)
		if err != nil {
			return nil, s.finishRun(ctx, run, job, err)
		}
		cleanup = sync.OnceFunc(cleanup)
		defer cleanup()
		ctx = outputCtx
	}
	if job.Generation > 0 {
		if s.deps.VerifyCoverage == nil {
			err = bterr.ErrInvalidConfig
		} else {
			err = s.deps.VerifyCoverage(outputCtx, job)
		}
		if err != nil {
			cleanup()
			return nil, s.finishRun(run.ctx, run, job, err)
		}
	}
	if job.ReplayMigration == nil {
		if err := recheckUnfrozen(outputCtx, job); err != nil {
			if cleanup != nil {
				cleanup()
			}
			return nil, s.finishRun(run.ctx, run, job, err)
		}
	}
	result, runErr := s.runJob(outputCtx, job)
	if runErr == nil && job.Generation > 0 {
		s.phase(ctx, job, "POST_RUN_VERIFICATION")
		runErr = s.deps.VerifyCoverage(outputCtx, job)
	}
	if runErr != nil && cleanup != nil {
		// Release the transaction connection before recording failure.
		cleanup()
		ctx = run.ctx
	}
	runErr = s.finishRun(ctx, run, job, runErr)
	if errors.Is(runErr, errJobCancelled) {
		// The cancelling request owns the persisted reason and event.
		return nil, runErr
	}
	if runErr != nil {
		if job.Status == valueobject.JobStatusFailed {
			s.publish(ctx, domevent.EventBacktestFailed, job.ID, domevent.BacktestFailedPayload{
				JobID: job.ID, UserID: job.UserID, Reason: job.FailureCode(runErr),
			})
		}
		return nil, runErr
	}
	s.publish(ctx, domevent.EventBacktestFinished, job.ID, domevent.BacktestFinishedPayload{
		JobID:        job.ID,
		UserID:       job.UserID,
		StrategyID:   job.StrategyID,
		TotalReturn:  result.Report.TotalReturn,
		AnnualReturn: result.Report.AnnualReturn,
		Sharpe:       result.Report.SharpeRatio,
		MaxDrawdown:  result.Report.MaxDrawdown,
	})
	result.Job = job
	return result, nil
}

func (s *service) startRun(ctx context.Context, id int64) (*backtestjob.BacktestJob, activeRun, error) {
	for {
		s.runMu.Lock()
		previous, active := s.active[id]
		if !active {
			break
		}
		s.runMu.Unlock()
		if !errors.Is(context.Cause(previous.ctx), errJobCancelled) {
			return nil, activeRun{}, bterr.ErrInvalidStateTransition
		}
		select {
		case <-previous.done:
		case <-ctx.Done():
			return nil, activeRun{}, ctx.Err()
		}
	}
	defer s.runMu.Unlock()
	job, err := s.deps.Jobs.Get(ctx, id)
	if err != nil {
		return nil, activeRun{}, err
	}
	if _, err := formulaprofile.Parse(string(formulaprofile.StoredSource(job.FormulaProfile))); err != nil {
		return nil, activeRun{}, err
	}
	if job.Status == valueobject.JobStatusCancelled {
		return nil, activeRun{}, errJobCancelled
	}
	if err := job.MarkRunning(s.deps.Clock()); err != nil {
		return nil, activeRun{}, err
	}
	if claimer, ok := s.deps.Jobs.(interface {
		ClaimRun(context.Context, *backtestjob.BacktestJob) (bool, error)
	}); ok {
		claimed, err := claimer.ClaimRun(ctx, job)
		if err != nil {
			return nil, activeRun{}, err
		}
		if !claimed {
			return nil, activeRun{}, bterr.ErrInvalidStateTransition
		}
	} else if err := s.deps.Jobs.Update(ctx, job); err != nil {
		return nil, activeRun{}, err
	}
	if job.Config.DecisionPolicy != nil {
		// PostgreSQL resets derived output in ClaimRun. In-memory stores are separate.
		for _, store := range []any{s.deps.Trades, s.deps.Orders, s.deps.Portfolios, s.deps.Reports, s.deps.Explains} {
			if reset, ok := store.(interface{ ResetDecisionRun(int64) }); ok {
				reset.ResetDecisionRun(id)
			}
		}
	}
	child, cancel := context.WithCancelCause(ctx)
	run := activeRun{ctx: child, cancel: cancel, done: make(chan struct{})}
	s.active[id] = run
	return job, run, nil
}

func (s *service) closeRun(id int64, run activeRun) {
	run.cancel(nil)
	s.runMu.Lock()
	defer s.runMu.Unlock()
	delete(s.active, id)
	close(run.done)
}

// Coalesce high-frequency matching and evaluation transitions. The final
// phase is always written by the output transaction, never a progress write.
func (s *service) phase(ctx context.Context, j *backtestjob.BacktestJob, name string) {
	j.Phase(name)
	if j.Generation <= 0 || name == "COMPLETED" {
		return
	}
	x := j.Config.Execution
	if (name == "MATCHING" || name == "COMPUTING" || name == "LOADING_DATA") && time.Since(x.LastSample) < time.Second {
		return
	}
	x.LastSample = time.Now()
	short, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	if repo, ok := s.deps.Jobs.(interface {
		Checkpoint(context.Context, *backtestjob.BacktestJob) error
	}); ok {
		if e := repo.Checkpoint(short, j); e != nil {
			log.Printf("[backtest] checkpoint deferred diagnostic_id=%s", x.ID)
		}
	}
}
func (s *service) finishRun(ctx context.Context, run activeRun, job *backtestjob.BacktestJob, err error) error {
	s.runMu.Lock()
	defer s.runMu.Unlock()
	if errors.Is(context.Cause(run.ctx), errJobCancelled) || errors.Is(err, errJobCancelled) {
		return errJobCancelled
	}
	if err != nil {
		if x := job.Config.Execution; x != nil {
			job.Phase(x.Stage)
			x.Code = job.FailureCode(err)
			x.CaptureDifference(err)
			log.Printf("[backtest] diagnostic_id=%s stage=%s error_code=%s", x.ID, x.Stage, x.Code)
		}
		job.Progress = min(job.Progress, .99)
		_ = job.MarkFailed(s.deps.Clock(), job.FailureCode(err))
		_ = s.persistJob(ctx, job)
		return err
	}
	s.phase(ctx, job, "COMPLETED")
	job.Progress = 1
	if err := job.MarkCompleted(s.deps.Clock()); err != nil {
		return err
	}
	job.Progress = 1
	return s.deps.Jobs.Update(ctx, job)
}

// persistJob writes lifecycle changes with a short fresh timeout. Worker
// contexts are intentionally cancelled on job timeout; using them for the
// FAILED update would leave rows stuck in RUNNING exactly when operators
// need the failure reason most.
func (s *service) persistJob(ctx context.Context, job *backtestjob.BacktestJob) error {
	if ctx == nil || ctx.Err() != nil {
		ctx = context.Background()
	}
	writeCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	return s.deps.Jobs.Update(writeCtx, job)
}

// collectRunResult reassembles a RunResult for a job that already finished.
func (s *service) collectRunResult(ctx context.Context, job *backtestjob.BacktestJob) (*RunResult, error) {
	rep, err := s.deps.Reports.Get(ctx, job.ID)
	if err != nil && err != bterr.ErrReportNotFound {
		return nil, err
	}
	trades, err := s.deps.Trades.ListByJob(ctx, job.ID)
	if err != nil {
		return nil, err
	}
	orders, err := s.deps.Orders.ListByJob(ctx, job.ID)
	if err != nil {
		return nil, err
	}
	snapshots, err := s.deps.Portfolios.ListSnapshots(ctx, job.ID)
	if err != nil {
		return nil, err
	}
	return &RunResult{Job: job, Report: rep, Trades: trades, Orders: orders, Snapshots: snapshots}, nil
}

// errJobCancelled is the internal sentinel used to abort runJob when an
// operator cancels a running job. It is converted into a CANCELLED row by
// executeJob and never surfaces to API callers verbatim.
var errJobCancelled = errors.New("backtest job cancelled")

const replayWindowDays = 60

// Only the owner of a frozen reader can opt in to retaining data between windows.
type windowReuser interface {
	BeginWindowReuse() func()
	EndWindow()
}

func countBars(bars map[string][]dommarket.Bar) int {
	total := 0
	for _, stockBars := range bars {
		total += len(stockBars)
	}
	return total
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// runJob is the actual day-by-day replay loop.
//
// The structure mirrors the TD's "Market Replay Engine" section: load
// market data in windows, iterate the trading calendar, evaluate the formula at
// the close of every rebalance day, queue orders, fill them at the next
// open, and snapshot the portfolio at every close. The work is split into
// small helper methods so each step is independently testable and easy to
// swap (e.g. a different rebalance trigger).
func (s *service) runJob(ctx context.Context, job *backtestjob.BacktestJob) (*RunResult, error) {
	ctx = replaydata.With(ctx, job.Config.ReplayData)
	s.phase(ctx, job, "LOADING_DATA")
	market := s.deps.MarketData
	var reuse windowReuser
	// Archives and providers with overlapping windows need the full index.
	skipHistory := !replaymetrics.Disabled(ctx, "index")
	indicatorAt := job.CreatedAt
	frozenInput := job.Config.SnapshotID != "" || job.Config.SnapshotFormat != 0
	if frozenInput {
		if s.deps.OpenFrozen == nil || job.ReplayMigration != nil {
			return nil, bterr.ErrInvalidConfig
		}
		var openErr error
		market, openErr = s.deps.OpenFrozen(ctx, job)
		if openErr != nil {
			return nil, openErr
		}
		if reuse, _ = market.(windowReuser); reuse != nil {
			release := reuse.BeginWindowReuse()
			defer release()
		}
	} else if source, ok := s.deps.Jobs.(interface {
		ArchivedInput(context.Context, int64) (*backtestjob.ReplayArchive, error)
	}); ok {
		archive, err := source.ArchivedInput(ctx, job.ID)
		if err != nil {
			return nil, err
		}
		if archive == nil && job.ReplayMigration != nil && job.ReplayMigration.TargetJobID == job.ID {
			return nil, fmt.Errorf("missing original archive")
		}
		if archive != nil {
			market = archive
			skipHistory = false
			indicatorAt = archive.OriginalCreatedAt
		}
	}
	if !indicatorAt.Equal(job.CreatedAt) {
		ctx = context.WithValue(ctx, replayIndicatorTimeKey{}, indicatorAt)
	}
	// Trading calendar: drives the replay. We tolerate a missing market
	// service by deriving the calendar from the loaded bars below, which
	// keeps the in-memory test fixture viable.
	calendar, err := loadCalendar(ctx, market, job)
	if err != nil {
		return nil, err
	}
	calendar = completeCalendarFromBars(calendar, nil, job.Range)
	// A provider normally has an authoritative trading calendar, allowing the
	// replay to load only a small rolling market-data window. Keep the legacy
	// full-range fallback when no calendar is available: it is needed by
	// lightweight providers that derive their calendar from the bars.
	var preloadedBars map[string][]dommarket.Bar
	if len(calendar) == 0 {
		preloadedBars, err = market.LoadBars(ctx, dommarket.BarsRequest{
			StockCodes:  job.Universe,
			Range:       job.Range,
			DataVersion: job.DataVersion,
		})
		if err != nil {
			return nil, err
		}
		if job.Config.Sessions != nil {
			return nil, bterr.ErrMarketDataMissing
		}
		if countBars(preloadedBars) == 0 {
			return nil, bterr.ErrMarketDataMissing
		}
		calendar = completeCalendarFromBars(nil, preloadedBars, job.Range)
	}
	if len(calendar) == 0 {
		return nil, bterr.ErrMarketDataMissing
	}

	if job.Config.FilterMode != "" {
		if job.Config.FilterMode != replaydata.RunStart || job.Config.FilterStart != calendar[0].Format(time.DateOnly) {
			return nil, bterr.ErrInvalidConfig
		}
		run := replaydata.NewFilterRun(job.Config.FilterStart, job.Config.DependencyDigest)
		run.Keep = job.Config.FilterBars
		if run.Check(job.Config.FilterStart, job.Config.DependencyDigest) != nil {
			return nil, bterr.ErrInvalidConfig
		}
		ctx = replaydata.WithFilters(ctx, run)
	}
	var decisions *decisionRun
	if job.Config.DecisionPolicy != nil || job.Config.TradingPlan != nil {
		if !job.Config.ValidPolicy() {
			return nil, bterr.ErrInvalidConfig
		}
		decisions = newDecisionRun(job)
	}
	port := domportfolio.New(job.ID, job.InitialCapital)
	var cashBook *domportfolio.CashBook
	if job.Config.SettlementVersion != "" {
		if job.Config.SettlementVersion != domportfolio.CashVersion {
			return nil, bterr.ErrInvalidConfig
		}
		cashBook, err = domportfolio.NewCashBook(job.InitialCapital, job.Config.MaxPositionCount)
		if err != nil {
			return nil, bterr.ErrInvalidConfig
		}
	}
	scope, err := sectionScopeFor(job)
	if err != nil {
		return nil, err
	}
	closing := closeBook{peak: job.InitialCapital, positions: map[string]*cycle{}}
	pendingOrders := make([]*domorder.Order, 0)
	allOrders := make([]*domorder.Order, 0)
	allTrades := make([]*domtrade.Trade, 0)
	snapshots := make([]domportfolio.Snapshot, 0, len(calendar))
	// Explanation payloads can be orders of magnitude larger than the rest of
	// a run: a full-market formula may produce thousands of signals per day.
	// Keep the buffer bounded and flush it during the replay instead of making
	// it live for the whole job.
	explainLogs := make([]domexplain.DailyLog, 0, explainLogBatchSize)
	explainLimit := explainSignalLimit(job)
	closePrices := make(map[string]float64, len(job.Universe))

	rebalanceTriggered := newRebalanceTrigger(job.Config.RebalanceFrequency)
	lastProgressWrite := time.Time{}

	hasBars := false
	policy := frozenPolicy(ctx, reuse, job.Config.SnapshotFormat)
	traceWindows := preloadedBars == nil && replaymetrics.HasWindowSink(ctx)
	replayComplete := false
	if traceWindows {
		defer func() {
			if !replayComplete {
				replaymetrics.EmitWindow(ctx, "aborted", replaymetrics.WindowStats{})
			}
		}()
	}
	var history map[string][]dommarket.Bar
	for windowStart := 0; windowStart < len(calendar); {
		windowEnd := minInt(windowStart+replayWindowDays, len(calendar))
		bars := preloadedBars
		if bars == nil {
			loadStart, loadEnd := calendar[windowStart], calendar[windowEnd-1]
			if windowStart == 0 && !job.Range.Start.IsZero() {
				loadStart = job.Range.Start
				if job.Generation > 0 || frozenInput && job.Config.WarmupStart != "" {
					warmup, err := valueobject.ParseDate(job.Config.WarmupStart)
					if err != nil || warmup.After(loadStart) {
						return nil, bterr.ErrInvalidConfig
					}
					loadStart = warmup
				}
			} else if windowStart > 0 {
				loadStart = calendar[windowStart-1].AddDate(0, 0, 1)
			}
			if windowEnd == len(calendar) && !job.Range.End.IsZero() {
				loadEnd = job.Range.End
			}
			if traceWindows {
				state := windowShape(history)
				state.FromDay, state.ToDay = windowDay(loadStart), windowDay(loadEnd)
				replaymetrics.EmitWindow(ctx, "beforeLoad", state)
			}
			s.phase(ctx, job, "LOADING_DATA")
			bars, err = market.LoadBars(ctx, dommarket.BarsRequest{
				StockCodes: job.Universe,
				Range: valueobject.DateRange{
					Start: loadStart,
					End:   loadEnd,
				},
				DataVersion: job.DataVersion,
			})
			if err != nil {
				return nil, err
			}
			if bars == nil {
				bars = make(map[string][]dommarket.Bar)
			}
			if !frozenInput {
				err = applySessions(bars, job.Config.Sessions, job.Universe, loadStart, loadEnd)
			}
			if err != nil {
				return nil, err
			}
			if traceWindows {
				replaymetrics.EmitWindow(ctx, "loaded", windowShape(bars))
			}
			// Preserve bar-derived dates when a provider's calendar is partial,
			// including the leading/trailing edges of the requested range.
			fromBars := calendarFromBars(bars, job.Range)
			calendar = mergeCalendar(calendar, fromBars, job.Range)
			lastDay := normalizeDate(loadEnd)
			windowEnd = sort.Search(len(calendar), func(i int) bool { return calendar[i].After(lastDay) })
			// Check both edges of the sorted date union. A provider may
			// deliver a future quote early or a previous quote late.
			if len(fromBars) > 0 && (fromBars[0].Before(normalizeDate(loadStart)) || fromBars[len(fromBars)-1].After(lastDay)) {
				skipHistory = false
			}
		}
		if !skipHistory || preloadedBars != nil {
			policy = replayWindowPolicy{}
		}
		policy.trace = traceWindows
		barIndex, anyBars, err := mergeReplayWindow(ctx, bars, history, skipHistory, policy)
		if err != nil {
			return nil, err
		}
		hasBars = hasBars || anyBars

		for i := windowStart; i < windowEnd; i++ {
			day := calendar[i]
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			if i > 0 && s.shouldPollJob(i, lastProgressWrite) {
				if err := s.pollJobState(ctx, job, float64(i)/float64(len(calendar))); err != nil {
					return nil, err
				}
				lastProgressWrite = s.deps.Clock()
			}
			matchedOrders := []domexplain.OrderEvent{}
			canceledCount := 0
			tradeEvents := []domexplain.TradeEvent{}

			// Delisting is effective before the open, including days with no orders.
			if sessions := job.Config.Sessions; sessions != nil && len(sessions.Delisting) > 0 {
				date := day.Format(time.DateOnly)
				last := sessions.Delisting
				if job.Config.Sample == nil {
					for code, pos := range port.Positions {
						if end := last[code]; end != "" && date >= end && pos != nil && pos.Quantity > 0 {
							s.phase(ctx, job, "MATCHING")
							return nil, backtestjob.ErrDelistedHolding
						}
					}
				} else {
					for _, code := range retire(port, last, date) {
						delete(closing.positions, code)
						decisions.removeRetired(code)
					}
				}
				active, canceled := cancelDelisted(port, cashBook, pendingOrders, last, date)
				if len(canceled) > 0 {
					if err := s.deps.Orders.BulkUpdateStatus(ctx, canceled); err != nil {
						return nil, err
					}
					if s.deps.Explains != nil {
						matchedOrders = ordersToExplain(canceled)
					}
					pendingOrders = active
					canceledCount = len(canceled)
				}
			}
			// Step 1: match orders queued the previous day at this day's open.
			if len(pendingOrders) > 0 {
				for code, pos := range port.Positions {
					if pos != nil {
						closing.positions[code].syncFactor(pos, pos.Quantity)
					}
				}
				barSnapshot := buildBarSnapshot(barIndex, bars, day, pendingOrders)
				costs, err := matchingCosts(job.Config, day)
				if err != nil {
					return nil, err
				}
				s.phase(ctx, job, "MATCHING")
				var fills []*domtrade.Trade
				if cashBook == nil {
					fills, _ = s.deps.Matching.Match(pendingOrders, barSnapshot, costs)
				} else {
					var caps map[string]float64
					if decisions != nil {
						caps = decisions.caps
					}
					fills, err = cashBook.Settle(day, port, pendingOrders, barSnapshot, costs, caps)
					if err != nil {
						return nil, err
					}
				}
				if decisions != nil {
					fills, _, err = decisions.settle(pendingOrders, fills, port.Cash)
					if err != nil {
						return nil, err
					}
				}
				for _, t := range fills {
					port.ApplyTrade(t)
					closing.fill(t, i, day)
				}
				if cashBook != nil {
					port.Cash = cashBook.Cash()
				}
				if canceledCount > 0 && cashBook != nil {
					for _, o := range pendingOrders {
						o.Settlement.Sequence += canceledCount
					}
				}
				if err := s.deps.Orders.BulkUpdateStatus(ctx, pendingOrders); err != nil {
					return nil, err
				}
				allTrades = append(allTrades, fills...)
				// Submitted orders are already in allOrders. Matching updates
				// those same objects in place, including rejected orders.
				if s.deps.Explains != nil {
					matchedOrders = append(matchedOrders, ordersToExplain(pendingOrders)...)
					tradeEvents = tradesToExplain(fills)
				}
				clear(pendingOrders)
				pendingOrders = pendingOrders[:0]
			}
			// Step 2: mark to market using close prices.
			closesAt(barIndex, bars, day, closePrices)
			port.MarkToMarket(closePrices)
			snapshot := port.Snapshot(day)
			snapshots = append(snapshots, snapshot)
			view := closing.mark(snapshot, i, barIndex, bars)
			if err := scope.bind(ctx, market, view, job, day.Format(time.DateOnly)); err != nil {
				return nil, err
			}
			dayCtx := trading.With(ctx, view)
			if s.deps.Explains != nil {
				dayCtx = trading.WithTrace(dayCtx, trading.SectionTrace{})
			}

			// Step 3: evaluate strategy. Trading mode is signal-driven and runs
			// every day so sell rules / risk exits can fire promptly. Rebalance
			// mode keeps the original scheduled target-portfolio behaviour.
			evaluated := decisions != nil || shouldEvaluateStrategy(job, i, day, rebalanceTriggered)
			rebalanceReason := explainRebalanceReason(job, i, evaluated)
			s.phase(ctx, job, "COMPUTING")
			var buySignals, sellSignals, rankingSignals []domexec.Signal
			submittedOrders := []domexplain.OrderEvent{}
			var orders []*domorder.Order
			var reasons map[string]string
			if decisions != nil {
				result, e := s.decide(dayCtx, decisions, job, port, day, closePrices, bars)
				if e != nil {
					return nil, e
				}
				reasons = result.reasons
				orders, buySignals, sellSignals, rankingSignals, rebalanceReason = result.orders, result.buy, result.sell, result.ranking, result.reason
			} else if evaluated || job.Config.FilterMode == replaydata.RunStart {
				runtimeCache := make(map[string]any)
				buySignals, err = s.executeStrategy(dayCtx, job, job.Formula, day, bars, runtimeCache)
				if err != nil {
					return nil, err
				}
				if job.Config.RankingRule != "" && (len(buySignals) > 0 || job.Config.FilterMode == replaydata.RunStart) {
					rankingSignals, err = s.executeStrategy(dayCtx, job, job.Config.RankingRule, day, bars, runtimeCache)
					if err != nil {
						return nil, err
					}
					buySignals = applyRankingScores(buySignals, rankingSignals)
				}
				sellSignals, err = s.executeSellStrategy(dayCtx, job, day, bars, runtimeCache)
				if err != nil {
					return nil, err
				}
				if evaluated {
					orders = s.generateOrders(job, port, buySignals, sellSignals, closePrices, day)
				} else {
					buySignals, sellSignals, rankingSignals = nil, nil, nil
				}
			}
			if evaluated {
				if len(orders) > 0 {
					if cashBook != nil && i == len(calendar)-1 {
						for seq, o := range orders {
							o.Settlement = domportfolio.CancelEvidence(port, o, cashBook, seq+1)
							o.Status = valueobject.OrderStatusCanceled
							o.Reason = "end_of_range"
						}
					}
					if cashBook != nil {
						for i, o := range orders {
							o.Priority = i
						}
					}
					if err := s.deps.Orders.BulkInsert(ctx, orders); err != nil {
						return nil, err
					}
					if i < len(calendar)-1 || cashBook == nil {
						pendingOrders = append(pendingOrders, orders...)
					}
					allOrders = append(allOrders, orders...)
					if s.deps.Explains != nil {
						submittedOrders = ordersToExplain(orders)
					}
				}
			}
			if s.deps.Explains != nil {
				buyLog := signalsToExplain(buySignals, "buy_rule", explainLimit)
				if decisions != nil {
					for k, sig := range buyLog {
						reason := reasons[sig.StockCode]
						if reason == "" {
							reason = "not_selected"
						}
						buyLog[k].Reason = reason
						if reason != "entry" {
							buyLog[k].Action = string(domexec.SignalHold)
						}
					}
					for k, o := range submittedOrders {
						delta := o.Quantity
						if o.Side == string(valueobject.OrderSideSell) {
							delta = -delta
						}
						submittedOrders[k].Reason = fmt.Sprintf("%s target=%d", o.Reason, decisions.book[o.StockCode].Shares+delta)
					}
				}
				annotateSections(buyLog, trading.Trace(dayCtx))
				sellLog := signalsToExplain(sellSignals, "sell_rule", explainLimit)
				annotateClosing(sellLog, job.Config.SellRule, trading.From(dayCtx))
				explainLogs = append(explainLogs, domexplain.DailyLog{
					JobID:             job.ID,
					TradeDate:         normalizeDate(day),
					UniverseSize:      len(job.Universe),
					Evaluated:         evaluated,
					ExecutionMode:     string(job.Config.ExecutionMode),
					RebalanceReason:   rebalanceReason,
					BuySignals:        buyLog,
					SellSignals:       sellLog,
					RankingSignals:    signalsToExplain(rankingSignals, "ranking_rule", explainLimit),
					SubmittedOrders:   submittedOrders,
					MatchedOrders:     matchedOrders,
					Trades:            tradeEvents,
					PortfolioSnapshot: portfolioToExplain(snapshot),
				})
				if len(explainLogs) == cap(explainLogs) {
					if err := s.flushExplainLogs(ctx, explainLogs); err != nil {
						return nil, err
					}
					explainLogs = explainLogs[:0]
				}
			}
		}
		if traceWindows {
			replaymetrics.EmitWindow(ctx, "played", windowShape(bars))
		}
		var retained int64
		if preloadedBars == nil && windowEnd < len(calendar) {
			if policy.detach && job.Config.LookbackBars > 0 {
				history = privateWindowHistory(history, bars)
				bars = nil // Drop the runner's reference before copying the tails.
				history, retained = copyWindowHistory(ctx, history, job.Config.LookbackBars, true)
				replaymetrics.Add(ctx, "window_detached", 1)
			} else {
				history, retained = copyWindowHistory(ctx, bars, job.Config.LookbackBars, false)
			}
		}
		if traceWindows {
			state := windowShape(history)
			state.OldRefs = retained
			state.Copied, state.Allocations = state.Rows, state.Stocks
			replaymetrics.EmitWindow(ctx, "afterTail", state)
		}
		if reuse != nil && preloadedBars == nil {
			reuse.EndWindow()
		}
		if traceWindows {
			replaymetrics.EmitWindow(ctx, "handoff", windowShape(history))
		}
		windowStart = windowEnd
	}
	if !hasBars {
		return nil, bterr.ErrMarketDataMissing
	}

	if traceWindows {
		replayComplete = true
		replaymetrics.EmitWindow(ctx, "persist", replaymetrics.WindowStats{})
	}
	// Only the final output transaction may publish 100%.
	s.phase(ctx, job, "PERSISTING")
	job.Progress = .99

	// Persist the trades / snapshots in bulk; report follows.
	if err := s.deps.Trades.BulkInsert(ctx, allTrades); err != nil {
		return nil, err
	}
	if err := s.deps.Portfolios.BulkInsertSnapshots(ctx, snapshots); err != nil {
		return nil, err
	}
	if err := s.flushExplainLogs(ctx, explainLogs); err != nil {
		return nil, err
	}

	rep := buildReport(metricsConfig{
		jobID:          job.ID,
		initialCapital: job.InitialCapital,
		startDate:      job.Range.Start,
		endDate:        job.Range.End,
		now:            s.deps.Clock(),
	}, snapshots, allTrades)
	if s.deps.VerifyAccount != nil {
		if err := s.deps.VerifyAccount(ctx, job); err != nil {
			return nil, err
		}
	}
	if err := s.deps.Reports.Save(ctx, rep); err != nil {
		return nil, err
	}

	return &RunResult{
		Job:       job,
		Report:    rep,
		Trades:    allTrades,
		Orders:    allOrders,
		Snapshots: snapshots,
	}, nil
}

type replayIndicatorTimeKey struct{}

func indicatorCutoff(ctx context.Context, createdAt time.Time) time.Time {
	if at, ok := ctx.Value(replayIndicatorTimeKey{}).(time.Time); ok {
		return at
	}
	return createdAt
}

// Keep actual per-stock bars across windows. Calendar-day lookbacks lose
// indicator history when a stock is suspended.
func retainReplayHistory(bars map[string][]dommarket.Bar, lookback int) map[string][]dommarket.Bar {
	out, _ := copyWindowHistory(context.Background(), bars, lookback, false)
	return out
}

// executeStrategy delegates to the configured StrategyExecutor. The
// LookbackBars hint is forwarded so adapters that talk to Formula's
// EvaluatorService can ask the data port for the right amount of history.
func shouldEvaluateStrategy(job *backtestjob.BacktestJob, dayIndex int, day time.Time, rebalanceTriggered func(time.Time) bool) bool {
	if job.Config.ExecutionMode == valueobject.ExecutionModeRebalance {
		// Advance the period tracker even when the first session is mandatory.
		return rebalanceTriggered(day) || dayIndex == 0
	}
	return true
}

func (s *service) executeStrategy(
	ctx context.Context,
	job *backtestjob.BacktestJob,
	formula string,
	day time.Time,
	bars map[string][]dommarket.Bar,
	runtimeCache map[string]any,
) ([]domexec.Signal, error) {
	if s.deps.Executor == nil {
		return nil, bterr.ErrEvaluatorUnavailable
	}
	if formula == "" {
		return nil, nil
	}
	evaluate := func(universe []string, cache map[string]any) ([]domexec.Signal, error) {
		// One frozen selection with no ranking or sell rule has no second
		// consumer. Keep per-stock memoization, omit cross-rule caches.
		if job.Config.SnapshotID != "" && formula == job.Formula && job.Config.RankingRule == "" && job.Config.SellRule == "" && job.Config.DecisionPolicy == nil {
			cache = nil
		}
		res, err := s.deps.Executor.Execute(ctx, domexec.Request{
			Archived:            job.Config.SnapshotID != "" || (job.ReplayMigration != nil && job.ReplayMigration.TargetJobID == job.ID),
			OwnerID:             job.UserID,
			RequireSessionBar:   job.Config.SettlementVersion == domportfolio.CashVersion,
			IndicatorRevisionAt: indicatorCutoff(ctx, job.CreatedAt),
			IndicatorRevision:   job.IndicatorRevision,
			Formula:             formula,
			FormulaProfile:      job.FormulaProfile,
			DailySnapshotID:     job.DailySnapshotID,
			AccountSnapshotID:   job.AccountSnapshotID,
			Universe:            universe,
			AsOfDate:            day,
			LookbackBars:        job.Config.LookbackBars,
			DataVersion:         job.DataVersion,
			Bars:                bars,
			RuntimeCache:        cache,
		})
		if err != nil {
			return nil, fmt.Errorf("FORMULA_RUNTIME_ERROR: %w", err)
		}
		if res == nil {
			return nil, nil
		}
		return res.Signals, nil
	}
	run := func() ([]domexec.Signal, error) { return evaluate(job.Universe, runtimeCache) }
	if key, ok := reuseKey(job, formula, day); ok {
		return s.signals.load(ctx, key, func() ([]domexec.Signal, error) {
			if len(job.Universe) < 4096 {
				return run()
			}
			// Only the per-security grammar admitted by reuseKey reaches this
			// path. Join both halves before any ranking, matching or cash mutation.
			mid := len(job.Universe) / 2
			type part struct {
				values []domexec.Signal
				err    error
			}
			// Only a completed per-day mean column can cross this boundary.
			// Generic formula scratch must remain local to each worker and rule.
			const shardKey = domexec.DailyMeanKey + ".shards"
			previous, _ := runtimeCache[shardKey].([2]any)
			leftCache, rightCache := make(map[string]any), make(map[string]any)
			if previous[0] != nil {
				leftCache[domexec.DailyMeanKey] = previous[0]
			}
			if previous[1] != nil {
				rightCache[domexec.DailyMeanKey] = previous[1]
			}
			left := make(chan part, 1)
			go func() { v, e := evaluate(job.Universe[:mid:mid], leftCache); left <- part{v, e} }()
			right, e := evaluate(job.Universe[mid:], rightCache)
			first := <-left
			if first.err != nil {
				return nil, first.err
			}
			if e != nil {
				return nil, e
			}
			if runtimeCache != nil && ctx.Err() == nil {
				runtimeCache[shardKey] = [2]any{leftCache[domexec.DailyMeanKey], rightCache[domexec.DailyMeanKey]}
			}
			return append(first.values, right...), nil
		})
	}
	return run()
}

func (s *service) executeSellStrategy(
	ctx context.Context,
	job *backtestjob.BacktestJob,
	day time.Time,
	bars map[string][]dommarket.Bar,
	runtimeCache map[string]any,
) ([]domexec.Signal, error) {
	if job.Config.ExecutionMode != valueobject.ExecutionModeTrading || job.Config.SellRule == "" {
		return nil, nil
	}
	return s.executeStrategy(ctx, job, job.Config.SellRule, day, bars, runtimeCache)
}

func (s *service) shouldPollJob(dayIndex int, lastWrite time.Time) bool {
	if dayIndex%5 == 0 {
		return true
	}
	return !lastWrite.IsZero() && s.deps.Clock().Sub(lastWrite) >= 3*time.Second
}

func (s *service) pollJobState(ctx context.Context, job *backtestjob.BacktestJob, progress float64) error {
	s.runMu.Lock()
	defer s.runMu.Unlock()
	if job.Generation > 0 || job.Config.SettlementVersion == domportfolio.CashVersion {
		if poller, ok := s.deps.Jobs.(interface {
			PollOutput(context.Context, *backtestjob.BacktestJob, float64) (bool, error)
		}); ok {
			cancelled, err := poller.PollOutput(ctx, job, min(.99, progress))
			if err != nil {
				return err
			}
			if cancelled {
				return errJobCancelled
			}
			return nil
		}
	}
	cur, err := s.deps.Jobs.Get(ctx, job.ID)
	if err != nil {
		return nil
	}
	if cur.Status == valueobject.JobStatusCancelled {
		return errJobCancelled
	}
	progress = min(progress, 0.99)
	if progress > job.Progress {
		job.Progress = min(progress, .99)
		_ = s.deps.Jobs.Update(ctx, job)
	}
	return nil
}

// generateOrders turns Signals into Orders using equal-weighted target
// allocation: pick up to MaxPositionCount BUY signals (sorted by score
// desc), close any held position not in the target set, and rebalance
// existing names by buying / selling deltas to the target lot.
//
// Lot size is fixed at 100 shares (A-share convention). Cash that does
// not fill a full lot is left idle; the next rebalance picks it up.
func (s *service) generateOrders(
	job *backtestjob.BacktestJob,
	port *domportfolio.Portfolio,
	buySignals []domexec.Signal,
	sellSignals []domexec.Signal,
	closePrices map[string]float64,
	day time.Time,
) []*domorder.Order {
	if job.Config.ExecutionMode == valueobject.ExecutionModeRebalance {
		return s.generateRebalanceOrders(job, port, buySignals, closePrices, day)
	}
	return s.generateTradingOrders(job, port, buySignals, sellSignals, closePrices, day)
}

func (s *service) generateRebalanceOrders(
	job *backtestjob.BacktestJob,
	port *domportfolio.Portfolio,
	signals []domexec.Signal,
	closePrices map[string]float64,
	day time.Time,
) []*domorder.Order {
	const lotSize = 100

	buys := rankedBuySignals(signals, job.Config.MaxPositionCount)

	target := make(map[string]struct{}, len(buys))
	for _, sig := range buys {
		target[sig.StockCode] = struct{}{}
	}

	orders := make([]*domorder.Order, 0)
	submittedAt := normalizeDate(day).Add(7 * time.Hour) // 15:00 in Beijing.

	// Sells first: anything held but not in the target set goes flat.
	for _, code := range sortedPositionCodes(port) {
		if _, keep := target[code]; keep {
			continue
		}
		pos := port.Position(code)
		if pos == nil || pos.Quantity <= 0 {
			continue
		}
		orders = append(orders, &domorder.Order{
			JobID:       job.ID,
			StockCode:   code,
			Side:        valueobject.OrderSideSell,
			Quantity:    pos.Quantity,
			Status:      valueobject.OrderStatusPending,
			SubmittedAt: submittedAt,
		})
	}

	// Buys: split available capital evenly across target stocks.
	if len(buys) > 0 {
		totalAsset := port.Cash
		if job.Config.SettlementVersion == domportfolio.CashVersion {
			for _, code := range sortedPositionCodes(port) {
				totalAsset += port.Positions[code].MarketValue
			}
		} else {
			for _, pos := range port.Positions {
				totalAsset += pos.MarketValue
			}
		}
		perStock := totalAsset / float64(len(buys))
		for _, sig := range buys {
			price, ok := closePrices[sig.StockCode]
			if !ok || price <= 0 || math.IsNaN(price) {
				continue
			}
			targetQty := int64(perStock/price/float64(lotSize)) * lotSize
			if targetQty <= 0 {
				continue
			}
			pos := port.Position(sig.StockCode)
			currentQty := int64(0)
			if pos != nil {
				currentQty = pos.Quantity
			}
			delta := targetQty - currentQty
			if delta > 0 {
				orders = append(orders, &domorder.Order{
					JobID:       job.ID,
					StockCode:   sig.StockCode,
					Side:        valueobject.OrderSideBuy,
					Quantity:    delta,
					Status:      valueobject.OrderStatusPending,
					SubmittedAt: submittedAt,
				})
			} else if delta < 0 {
				orders = append(orders, &domorder.Order{
					JobID:       job.ID,
					StockCode:   sig.StockCode,
					Side:        valueobject.OrderSideSell,
					Quantity:    -delta,
					Status:      valueobject.OrderStatusPending,
					SubmittedAt: submittedAt,
				})
			}
		}
	}

	return orders
}

func (s *service) generateTradingOrders(
	job *backtestjob.BacktestJob,
	port *domportfolio.Portfolio,
	buySignals []domexec.Signal,
	sellSignals []domexec.Signal,
	closePrices map[string]float64,
	day time.Time,
) []*domorder.Order {
	const lotSize = 100

	orders := make([]*domorder.Order, 0)
	submittedAt := normalizeDate(day).Add(7 * time.Hour) // 15:00 in Beijing.
	sellSet := signalSet(sellSignals)

	for _, code := range sortedPositionCodes(port) {
		if _, ok := sellSet[code]; !ok {
			continue
		}
		pos := port.Position(code)
		if pos == nil || pos.Quantity <= 0 {
			continue
		}
		orders = append(orders, &domorder.Order{
			JobID:       job.ID,
			StockCode:   code,
			Side:        valueobject.OrderSideSell,
			Quantity:    pos.Quantity,
			Status:      valueobject.OrderStatusPending,
			SubmittedAt: submittedAt,
		})
	}

	openSlots := job.Config.MaxPositionCount - len(port.Positions)
	if openSlots <= 0 {
		return orders
	}
	buys := rankedBuySignals(buySignals, job.Config.MaxPositionCount)
	if len(buys) == 0 {
		return orders
	}

	selected := make([]domexec.Signal, 0, openSlots)
	for _, sig := range buys {
		if len(selected) >= openSlots {
			break
		}
		if port.Position(sig.StockCode) != nil {
			continue
		}
		if _, selling := sellSet[sig.StockCode]; selling {
			continue
		}
		selected = append(selected, sig)
	}
	if len(selected) == 0 || port.Cash <= 0 {
		return orders
	}

	perStock := port.Cash / float64(len(selected))
	for _, sig := range selected {
		price, ok := closePrices[sig.StockCode]
		if !ok || price <= 0 || math.IsNaN(price) {
			continue
		}
		qty := int64(perStock/price/float64(lotSize)) * lotSize
		if qty <= 0 {
			continue
		}
		orders = append(orders, &domorder.Order{
			JobID:       job.ID,
			StockCode:   sig.StockCode,
			Side:        valueobject.OrderSideBuy,
			Quantity:    qty,
			Status:      valueobject.OrderStatusPending,
			SubmittedAt: submittedAt,
		})
	}

	return orders
}

func rankedBuySignals(signals []domexec.Signal, limit int) []domexec.Signal {
	if limit > 0 && limit < len(signals) {
		// Preserve the legacy stable-sort behavior for unordered NaN scores.
		orderedScores := true
		for _, sig := range signals {
			if sig.Action == domexec.SignalBuy && math.IsNaN(sig.Score) {
				orderedScores = false
				break
			}
		}
		if orderedScores {
			return topBuySignals(signals, limit)
		}
	}
	buys := make([]domexec.Signal, 0, len(signals))
	for _, sig := range signals {
		if sig.Action != domexec.SignalBuy {
			continue
		}
		buys = append(buys, sig)
	}
	sort.SliceStable(buys, func(i, j int) bool {
		if buys[i].Score == buys[j].Score {
			return buys[i].StockCode < buys[j].StockCode
		}
		return buys[i].Score > buys[j].Score
	})
	if limit > 0 && len(buys) > limit {
		return buys[:limit]
	}
	return buys
}

// Keep only the best K indices, with the weakest candidate at the heap root.
// Original indices break exact ties to match the stable full-sort behavior.
type buySignalHeap struct {
	signals []domexec.Signal
	indices []int
}

func (h buySignalHeap) Len() int { return len(h.indices) }
func (h buySignalHeap) Less(i, j int) bool {
	a, b := h.indices[i], h.indices[j]
	left, right := h.signals[a], h.signals[b]
	if left.Score != right.Score {
		return left.Score < right.Score
	}
	if left.StockCode != right.StockCode {
		return left.StockCode > right.StockCode
	}
	return a > b
}
func (h buySignalHeap) Swap(i, j int) { h.indices[i], h.indices[j] = h.indices[j], h.indices[i] }
func (h *buySignalHeap) Push(x any)   { h.indices = append(h.indices, x.(int)) }
func (h *buySignalHeap) Pop() any {
	n := len(h.indices) - 1
	x := h.indices[n]
	h.indices = h.indices[:n]
	return x
}

func topBuySignals(signals []domexec.Signal, limit int) []domexec.Signal {
	h := buySignalHeap{signals: signals, indices: make([]int, 0, limit)}
	for i, sig := range signals {
		if sig.Action != domexec.SignalBuy {
			continue
		}
		if len(h.indices) < limit {
			h.indices = append(h.indices, i)
			if len(h.indices) == limit {
				heap.Init(&h)
			}
			continue
		}
		worst := signals[h.indices[0]]
		if sig.Score > worst.Score || (sig.Score == worst.Score && sig.StockCode < worst.StockCode) {
			h.indices[0] = i
			heap.Fix(&h, 0)
		}
	}
	sort.Slice(h.indices, func(i, j int) bool { return h.Less(j, i) })
	out := make([]domexec.Signal, len(h.indices))
	for i, index := range h.indices {
		out[i] = signals[index]
	}
	return out
}

func signalSet(signals []domexec.Signal) map[string]struct{} {
	out := make(map[string]struct{}, len(signals))
	for _, sig := range signals {
		if sig.StockCode == "" || sig.Action != domexec.SignalBuy {
			continue
		}
		out[sig.StockCode] = struct{}{}
	}
	return out
}

func applyRankingScores(buySignals []domexec.Signal, rankingSignals []domexec.Signal) []domexec.Signal {
	if len(buySignals) == 0 || len(rankingSignals) == 0 {
		return buySignals
	}
	scores := make(map[string]float64, len(rankingSignals))
	for _, sig := range rankingSignals {
		if sig.StockCode == "" {
			continue
		}
		scores[sig.StockCode] = sig.Score
	}
	out := make([]domexec.Signal, len(buySignals))
	copy(out, buySignals)
	for i := range out {
		if score, ok := scores[out[i].StockCode]; ok {
			out[i].Score = score
		}
	}
	return out
}

func explainRebalanceReason(job *backtestjob.BacktestJob, dayIndex int, evaluated bool) string {
	if !evaluated {
		return ""
	}
	if job.Config.ExecutionMode == valueobject.ExecutionModeTrading {
		return "signal_scan"
	}
	if dayIndex == 0 {
		return "initial_rebalance"
	}
	return "scheduled_rebalance"
}

func matchingCosts(cfg backtestjob.Config, day time.Time) (dommatch.CostConfig, error) {
	rate, err := cfg.SellDutyRate(day)
	if err != nil {
		return dommatch.CostConfig{}, err
	}
	return dommatch.CostConfig{
		CommissionRate: cfg.CommissionRate,
		StampDutyRate:  rate,
		MinCommission:  cfg.MinCommission,
		SlippageRate:   cfg.SlippageRate,
	}, nil
}

const (
	explainLogBatchSize = 20
	maxExplainSignals   = 100
)

// explainSignalLimit bounds diagnostic payload size. The execution path
// still receives every signal; this applies only to data displayed to users.
func explainSignalLimit(job *backtestjob.BacktestJob) int {
	limit := job.Config.MaxPositionCount * 5
	if limit < 20 {
		limit = 20
	}
	if limit > maxExplainSignals {
		return maxExplainSignals
	}
	return limit
}

func (s *service) flushExplainLogs(ctx context.Context, logs []domexplain.DailyLog) error {
	if s.deps.Explains == nil || len(logs) == 0 {
		return nil
	}
	if err := s.deps.Explains.BulkInsert(ctx, logs); err != nil {
		return err
	}
	// Reslicing alone keeps nested signal/order payloads reachable until
	// every slot is overwritten by the next batch.
	clear(logs)
	return nil
}

func signalsToExplain(signals []domexec.Signal, reason string, limit int) []domexplain.Signal {
	if limit <= 0 || len(signals) == 0 {
		return nil
	}
	if limit > len(signals) {
		limit = len(signals)
	}
	out := make([]domexplain.Signal, 0, limit)
	for _, sig := range signals[:limit] {
		out = append(out, domexplain.Signal{
			StockCode: sig.StockCode,
			Action:    string(sig.Action),
			Score:     sig.Score,
			Reason:    reason,
		})
	}
	return out
}

func ordersToExplain(orders []*domorder.Order) []domexplain.OrderEvent {
	out := make([]domexplain.OrderEvent, 0, len(orders))
	for _, ord := range orders {
		if ord == nil {
			continue
		}
		price := ord.FilledPrice
		if price == 0 {
			price = ord.LimitPrice
		}
		out = append(out, domexplain.OrderEvent{
			StockCode: ord.StockCode,
			Side:      string(ord.Side),
			Quantity:  ord.Quantity,
			Price:     price,
			Status:    string(ord.Status), OrderID: ord.ID, FilledQty: ord.FilledQty,
			Reason: ord.Reason,
		})
	}
	return out
}

func tradesToExplain(trades []*domtrade.Trade) []domexplain.TradeEvent {
	out := make([]domexplain.TradeEvent, 0, len(trades))
	for _, tr := range trades {
		if tr == nil {
			continue
		}
		out = append(out, domexplain.TradeEvent{
			StockCode:  tr.StockCode,
			Side:       string(tr.Side),
			Quantity:   tr.Quantity,
			Price:      tr.Price,
			Commission: tr.Commission,
		})
	}
	return out
}

func portfolioToExplain(snapshot domportfolio.Snapshot) domexplain.PortfolioState {
	return domexplain.PortfolioState{
		Cash:          snapshot.Cash,
		MarketValue:   snapshot.MarketValue,
		TotalAsset:    snapshot.TotalAsset,
		PositionCount: len(snapshot.Positions),
	}
}

func sortedPositionCodes(port *domportfolio.Portfolio) []string {
	codes := make([]string, 0, len(port.Positions))
	for code := range port.Positions {
		codes = append(codes, code)
	}
	sort.Strings(codes)
	return codes
}

// loadCalendar tries the configured market data provider first; if the
// adapter is wired against an in-memory port that does not implement
// TradingDays the caller falls back to a calendar derived from the loaded
// bars (every day with at least one bar across the universe is considered
// a trading day).
func loadCalendar(ctx context.Context, market dommarket.Provider, job *backtestjob.BacktestJob) ([]time.Time, error) {
	if market == nil {
		return nil, bterr.ErrMarketDataMissing
	}
	days, err := market.TradingDays(ctx, dommarket.CalendarRequest{
		Range:  job.Range,
		Market: "CN",
	})
	if err != nil {
		return nil, err
	}
	return days, nil
}

func indexReplayWindow(ctx context.Context, bars, history map[string][]dommarket.Bar, skipHistory bool) (map[string]map[time.Time]int, bool) {
	idx, anyBars, _ := mergeReplayWindow(ctx, bars, history, skipHistory, replayWindowPolicy{})
	return idx, anyBars
}

func indexBars(in map[string][]dommarket.Bar) map[string]map[time.Time]int {
	idx, _ := indexReplayWindow(context.Background(), in, nil, false)
	return idx
}

// calendarFromBars derives a calendar from the union of bar dates within
// the job range. Used when the market data adapter does not expose a
// TradingDays implementation (in-memory fixture).
func calendarFromBars(in map[string][]dommarket.Bar, rng valueobject.DateRange) []time.Time {
	seen := make(map[time.Time]struct{})
	start, end := normalizeDate(rng.Start), normalizeDate(rng.End)
	for _, bars := range in {
		for _, b := range bars {
			d := normalizeDate(b.TradeDate)
			if !rng.Start.IsZero() && d.Before(start) {
				continue
			}
			if !rng.End.IsZero() && d.After(end) {
				continue
			}
			seen[d] = struct{}{}
		}
	}
	out := make([]time.Time, 0, len(seen))
	for d := range seen {
		out = append(out, d)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Before(out[j]) })
	return out
}

func completeCalendarFromBars(calendar []time.Time, bars map[string][]dommarket.Bar, rng valueobject.DateRange) []time.Time {
	return mergeCalendar(calendar, calendarFromBars(bars, rng), rng)
}

func mergeCalendar(calendar, fromBars []time.Time, rng valueobject.DateRange) []time.Time {
	if len(calendar) == 0 {
		return fromBars
	}
	seen := make(map[time.Time]struct{}, len(calendar)+len(fromBars))
	out := make([]time.Time, 0, len(calendar)+len(fromBars))
	for _, day := range calendar {
		d := normalizeDate(day)
		if !inRange(d, rng) {
			continue
		}
		if _, ok := seen[d]; ok {
			continue
		}
		seen[d] = struct{}{}
		out = append(out, d)
	}
	for _, day := range fromBars {
		d := normalizeDate(day)
		if _, ok := seen[d]; ok {
			continue
		}
		seen[d] = struct{}{}
		out = append(out, d)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Before(out[j]) })
	return out
}

func inRange(day time.Time, rng valueobject.DateRange) bool {
	if !rng.Start.IsZero() && day.Before(normalizeDate(rng.Start)) {
		return false
	}
	if !rng.End.IsZero() && day.After(normalizeDate(rng.End)) {
		return false
	}
	return true
}

// buildBarSnapshot loads only the stocks referenced by pending orders at the
// given trade date. Missing bars remain absent for matching to reject them.
func buildBarSnapshot(idx map[string]map[time.Time]int, bars map[string][]dommarket.Bar, day time.Time, orders []*domorder.Order) map[string]dommatch.BarSnapshot {
	out := make(map[string]dommatch.BarSnapshot, len(orders))
	d := normalizeDate(day)
	for _, order := range orders {
		if order == nil {
			continue
		}
		code := order.StockCode
		barOffset, ok := idx[code][d]
		if !ok {
			continue
		}
		bar := bars[code][barOffset]
		out[code] = dommatch.BarSnapshot{
			FillTime:  d.Add(90 * time.Minute), // 09:30 in Beijing.
			Halted:    bar.Halted,
			LimitUp:   bar.OpeningLimit == 1,
			LimitDown: bar.OpeningLimit == -1,
			Open:      bar.Open,
			High:      bar.High,
			Low:       bar.Low,
			Close:     bar.Close,
			Volume:    bar.Volume,
		}
	}
	return out
}

// closesAt refreshes a reusable stock-code -> close-price map for the given day.
// Missing bars surface as NaN, which Portfolio.MarkToMarket interprets as
// "no update".
func closesAt(idx map[string]map[time.Time]int, bars map[string][]dommarket.Bar, day time.Time, out map[string]float64) {
	clear(out)
	d := normalizeDate(day)
	for code, days := range idx {
		barOffset, ok := days[d]
		if !ok {
			out[code] = math.NaN()
			continue
		}
		out[code] = bars[code][barOffset].Close
	}
}

// normalizeDate truncates t to UTC midnight so map lookups are stable.
func normalizeDate(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}

// newRebalanceTrigger returns a closure that decides whether a given trade
// date is a rebalance day. The logic is intentionally calendar-driven for
// the MVP; signal-driven rebalancing belongs in the next iteration.
func newRebalanceTrigger(freq valueobject.RebalanceFrequency) func(time.Time) bool {
	switch freq {
	case valueobject.RebalanceWeekly:
		var lastWeek int
		return func(d time.Time) bool {
			y, w := d.ISOWeek()
			key := y*100 + w
			if key == lastWeek {
				return false
			}
			lastWeek = key
			return true
		}
	case valueobject.RebalanceMonthly:
		var lastMonth time.Month
		var lastYear int
		return func(d time.Time) bool {
			if d.Year() == lastYear && d.Month() == lastMonth {
				return false
			}
			lastYear = d.Year()
			lastMonth = d.Month()
			return true
		}
	default:
		return func(time.Time) bool { return true }
	}
}

// silence "imported and not used" across helper packages that only appear
// in branches when the engine is exercised.
var _ = uuid.NewString
var _ = fmt.Sprintf
