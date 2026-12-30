// Package memory provides in-process implementations of the Backtest
// repositories. They power local tests, CI smoke runs, and dev mode
// when no Postgres DSN is configured. Postgres adapters slot in alongside
// these without changing the application layer.
package memory

import (
	"context"
	"fmt"
	"slices"
	"sort"
	"sync"
	"time"

	"github.com/agoXQ/QuantLab/app/backtest/domain/backtestjob"
	bterr "github.com/agoXQ/QuantLab/app/backtest/domain/errors"
	"github.com/agoXQ/QuantLab/app/backtest/domain/explain"
	"github.com/agoXQ/QuantLab/app/backtest/domain/order"
	"github.com/agoXQ/QuantLab/app/backtest/domain/portfolio"
	"github.com/agoXQ/QuantLab/app/backtest/domain/report"
	"github.com/agoXQ/QuantLab/app/backtest/domain/trade"
)

// JobRepository is an in-memory backtestjob.Repository.
type JobRepository struct {
	hidden map[int64]bool
	mu     sync.RWMutex
	seq    int64
	data   map[int64]*backtestjob.BacktestJob
}

// NewJobRepository returns an empty JobRepository.
func NewJobRepository() *JobRepository {
	return &JobRepository{data: make(map[int64]*backtestjob.BacktestJob)}
}

// Create assigns a monotonic ID and stores a deep copy of the job.
func (r *JobRepository) Create(_ context.Context, job *backtestjob.BacktestJob) error {
	if job == nil {
		return bterr.ErrInvalidJob
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.seq++
	job.ID = r.seq
	cp := cloneJob(job)
	r.data[cp.ID] = &cp
	return nil
}

// Update overwrites the stored copy. Updates are by-value so callers can
// keep mutating their local handle without poisoning the repository.
func (r *JobRepository) Update(_ context.Context, job *backtestjob.BacktestJob) error {
	if job == nil || job.ID == 0 {
		return bterr.ErrInvalidJob
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.data[job.ID]; !ok {
		return bterr.ErrJobNotFound
	}
	cp := cloneJob(job)
	r.data[job.ID] = &cp
	return nil
}

// Get returns a copy of the stored job or ErrJobNotFound.
func (r *JobRepository) Get(_ context.Context, id int64) (*backtestjob.BacktestJob, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	job, ok := r.data[id]
	if !ok {
		return nil, bterr.ErrJobNotFound
	}
	cp := cloneJob(job)
	return &cp, nil
}

// List returns jobs filtered by the query. Results are newest-first.
func (r *JobRepository) List(_ context.Context, q backtestjob.ListQuery) ([]*backtestjob.BacktestJob, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]*backtestjob.BacktestJob, 0, len(r.data))
	for _, j := range r.data {
		if q.VisibleOnly && r.hidden[j.ID] {
			continue
		}
		if q.BeforeID > 0 && j.ID >= q.BeforeID {
			continue
		}
		if q.UserID != 0 && j.UserID != q.UserID {
			if q.OwnerOnly || j.UserID != 0 {
				continue
			}
		}
		if q.StrategyID != 0 && j.StrategyID != q.StrategyID {
			continue
		}
		if q.VersionID != 0 && j.VersionID != q.VersionID {
			continue
		}
		if q.Status != "" && j.Status != q.Status {
			continue
		}
		cp := cloneJob(j)
		out = append(out, &cp)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID > out[j].ID })
	if q.Limit > 0 && len(out) > q.Limit {
		out = out[:q.Limit]
	}
	return out, nil
}

func (r *JobRepository) Count(_ context.Context, q backtestjob.ListQuery) (int64, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	var count int64
	for _, j := range r.data {
		if q.VisibleOnly && r.hidden[j.ID] {
			continue
		}
		if q.UserID != 0 && j.UserID != q.UserID {
			continue
		}
		if q.StrategyID != 0 && j.StrategyID != q.StrategyID {
			continue
		}
		if q.VersionID != 0 && j.VersionID != q.VersionID {
			continue
		}
		if q.Status != "" && j.Status != q.Status {
			continue
		}
		count++
	}
	return count, nil
}

func (r *JobRepository) DashboardMetrics(_ context.Context, activeSince, todayStart, tomorrowStart time.Time) (int64, int64, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	strategies := make(map[int64]struct{})
	var today int64
	for _, job := range r.data {
		if job.StartedAt == nil || job.StartedAt.Before(activeSince) || !job.StartedAt.Before(tomorrowStart) {
			continue
		}
		if job.StrategyID > 0 {
			strategies[job.StrategyID] = struct{}{}
		}
		if !job.StartedAt.Before(todayStart) {
			today++
		}
	}
	return int64(len(strategies)), today, nil
}

// OrderRepository is an in-memory order.Repository.
type OrderRepository struct {
	mu    sync.RWMutex
	seq   int64
	byJob map[int64][]*order.Order
}

// NewOrderRepository returns an empty OrderRepository.
func NewOrderRepository() *OrderRepository {
	return &OrderRepository{byJob: make(map[int64][]*order.Order)}
}

// BulkInsert assigns IDs and stores copies grouped by JobID.
func (r *OrderRepository) BulkInsert(_ context.Context, orders []*order.Order) error {
	if len(orders) == 0 {
		return nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, o := range orders {
		if o == nil {
			continue
		}
		r.seq++
		o.ID = r.seq
		cp := copyOrder(o)
		r.byJob[cp.JobID] = append(r.byJob[cp.JobID], &cp)
	}
	return nil
}

// BulkUpdateStatus writes final matching statuses back to stored orders.
func (r *OrderRepository) BulkUpdateStatus(_ context.Context, orders []*order.Order) error {
	if len(orders) == 0 {
		return nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	changes := map[*order.Order]*order.Order{}
	for _, o := range orders {
		if o == nil || o.ID <= 0 {
			continue
		}
		items := r.byJob[o.JobID]
		i := sort.Search(len(items), func(i int) bool { return items[i].ID >= o.ID })
		if i == len(items) || items[i].ID != o.ID || items[i].Status != "PENDING" || changes[items[i]] != nil {
			return fmt.Errorf("stale order %d", o.ID)
		}
		changes[items[i]] = o
	}
	for dst, src := range changes {
		*dst = copyOrder(src)
	}
	return nil
}

func copyOrder(o *order.Order) order.Order {
	cp := *o
	if o.Settlement != nil {
		detail := *o.Settlement
		cp.Settlement = &detail
	}
	if o.FilledAt != nil {
		at := *o.FilledAt
		cp.FilledAt = &at
	}
	return cp
}

// ListByJob returns all orders attached to a job, ordered by submission time.
func (r *OrderRepository) ListByJob(_ context.Context, jobID int64) ([]*order.Order, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	src := r.byJob[jobID]
	out := make([]*order.Order, len(src))
	for i, o := range src {
		cp := copyOrder(o)
		out[i] = &cp
	}
	sort.SliceStable(out, func(i, j int) bool {
		return out[i].SubmittedAt.Before(out[j].SubmittedAt)
	})
	return out, nil
}

// TradeRepository is an in-memory trade.Repository.
type TradeRepository struct {
	mu    sync.RWMutex
	seq   int64
	byJob map[int64][]*trade.Trade
}

// NewTradeRepository returns an empty TradeRepository.
func NewTradeRepository() *TradeRepository {
	return &TradeRepository{byJob: make(map[int64][]*trade.Trade)}
}

// BulkInsert assigns IDs and stores copies grouped by JobID.
func (r *TradeRepository) BulkInsert(_ context.Context, trades []*trade.Trade) error {
	if len(trades) == 0 {
		return nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, t := range trades {
		if t == nil {
			continue
		}
		r.seq++
		t.ID = r.seq
		cp := *t
		r.byJob[cp.JobID] = append(r.byJob[cp.JobID], &cp)
	}
	return nil
}

// ListByJob returns trades for the job ordered by trade time then id.
func (r *TradeRepository) ListByJob(_ context.Context, jobID int64) ([]*trade.Trade, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	src := r.byJob[jobID]
	out := make([]*trade.Trade, len(src))
	for i, t := range src {
		cp := *t
		out[i] = &cp
	}
	sort.SliceStable(out, func(i, j int) bool {
		if !out[i].TradeTime.Equal(out[j].TradeTime) {
			return out[i].TradeTime.Before(out[j].TradeTime)
		}
		return out[i].ID < out[j].ID
	})
	return out, nil
}

// PortfolioRepository is an in-memory portfolio snapshot store.
type PortfolioRepository struct {
	mu    sync.RWMutex
	byJob map[int64][]portfolio.Snapshot
}

// NewPortfolioRepository returns an empty PortfolioRepository.
func NewPortfolioRepository() *PortfolioRepository {
	return &PortfolioRepository{byJob: make(map[int64][]portfolio.Snapshot)}
}

// BulkInsertSnapshots appends snapshots to the per-job slice.
func (r *PortfolioRepository) BulkInsertSnapshots(_ context.Context, snapshots []portfolio.Snapshot) error {
	if len(snapshots) == 0 {
		return nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, s := range snapshots {
		// Defensive copy of the position slice so callers can keep
		// mutating their local snapshots.
		positions := make([]portfolio.Position, len(s.Positions))
		copy(positions, s.Positions)
		s.Positions = positions
		r.byJob[s.JobID] = append(r.byJob[s.JobID], s)
	}
	return nil
}

// ListSnapshots returns snapshots ordered by trade date.
func (r *PortfolioRepository) ListSnapshots(_ context.Context, jobID int64) ([]portfolio.Snapshot, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	src := r.byJob[jobID]
	out := make([]portfolio.Snapshot, len(src))
	copy(out, src)
	sort.SliceStable(out, func(i, j int) bool {
		return out[i].TradeDate.Before(out[j].TradeDate)
	})
	return out, nil
}

// ReportRepository is an in-memory report.Repository keyed by JobID.
type ReportRepository struct {
	mu   sync.RWMutex
	data map[int64]*report.PerformanceReport
}

// NewReportRepository returns an empty ReportRepository.
func NewReportRepository() *ReportRepository {
	return &ReportRepository{data: make(map[int64]*report.PerformanceReport)}
}

// Save writes a copy of the report.
func (r *ReportRepository) Save(_ context.Context, rep *report.PerformanceReport) error {
	if rep == nil {
		return bterr.ErrReportNotFound
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	cp := *rep
	cp.EquityCurve = append([]report.EquityPoint{}, rep.EquityCurve...)
	r.data[rep.JobID] = &cp
	return nil
}

// Get returns the saved report or ErrReportNotFound.
func (r *ReportRepository) Get(_ context.Context, jobID int64) (*report.PerformanceReport, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	rep, ok := r.data[jobID]
	if !ok {
		return nil, bterr.ErrReportNotFound
	}
	cp := *rep
	cp.EquityCurve = append([]report.EquityPoint{}, rep.EquityCurve...)
	return &cp, nil
}

// ExplainRepository is an in-memory explain.Repository keyed by JobID.
type ExplainRepository struct {
	mu    sync.RWMutex
	byJob map[int64][]explain.DailyLog
}

// NewExplainRepository returns an empty ExplainRepository.
func NewExplainRepository() *ExplainRepository {
	return &ExplainRepository{byJob: make(map[int64][]explain.DailyLog)}
}

// BulkInsert upserts copies of daily explanation logs.
func (r *ExplainRepository) BulkInsert(_ context.Context, logs []explain.DailyLog) error {
	if len(logs) == 0 {
		return nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, log := range logs {
		cp := cloneExplainLog(log)
		items := r.byJob[cp.JobID]
		replaced := false
		for i := range items {
			if sameDate(items[i].TradeDate, cp.TradeDate) {
				items[i] = cp
				replaced = true
				break
			}
		}
		if !replaced {
			items = append(items, cp)
		}
		r.byJob[cp.JobID] = items
	}
	return nil
}

// ListByJob returns explanation logs ordered by trade date.
func (r *ExplainRepository) ListByJob(_ context.Context, jobID int64, limit int) ([]explain.DailyLog, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	src := r.byJob[jobID]
	out := make([]explain.DailyLog, len(src))
	for i, log := range src {
		out[i] = cloneExplainLog(log)
	}
	sort.SliceStable(out, func(i, j int) bool {
		return out[i].TradeDate.Before(out[j].TradeDate)
	})
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

func cloneExplainLog(log explain.DailyLog) explain.DailyLog {
	log.BuySignals = append([]explain.Signal{}, log.BuySignals...)
	log.SellSignals = append([]explain.Signal{}, log.SellSignals...)
	log.RankingSignals = append([]explain.Signal{}, log.RankingSignals...)
	log.SubmittedOrders = append([]explain.OrderEvent{}, log.SubmittedOrders...)
	log.MatchedOrders = append([]explain.OrderEvent{}, log.MatchedOrders...)
	log.Trades = append([]explain.TradeEvent{}, log.Trades...)
	return log
}

func sameDate(left, right time.Time) bool {
	ly, lm, ld := left.Date()
	ry, rm, rd := right.Date()
	return ly == ry && lm == rm && ld == rd
}

func cloneJob(j *backtestjob.BacktestJob) backtestjob.BacktestJob {
	cp := *j
	cp.Config.TradingPlan = j.Config.TradingPlan.Clone()
	if policy := j.Config.DecisionPolicy; policy != nil {
		v := *policy
		v.Steps = slices.Clone(policy.Steps)
		cp.Config.DecisionPolicy = &v
	}
	return cp
}

func (r *OrderRepository) ResetDecisionRun(id int64) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.byJob, id)
}

func (r *TradeRepository) ResetDecisionRun(id int64) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.byJob, id)
}

func (r *PortfolioRepository) ResetDecisionRun(id int64) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.byJob, id)
}

func (r *ReportRepository) ResetDecisionRun(id int64) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.data, id)
}

func (r *ExplainRepository) ResetDecisionRun(id int64) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.byJob, id)
}

func (r *JobRepository) Hide(_ context.Context, id, owner int64) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	j := r.data[id]
	if j == nil {
		return bterr.ErrJobNotFound
	}
	if owner <= 0 || j.UserID != owner {
		return bterr.ErrJobOwner
	}
	if r.hidden[id] {
		return nil
	}
	if replay := j.ReplayMigration; replay != nil {
		if replay.TargetJobID == id {
			return bterr.ErrJobNotHideable
		}
		switch replay.Status {
		case "succeeded", "blocked", "failed", "cancelled":
		default:
			return bterr.ErrJobNotHideable
		}
	}
	if !j.Status.IsTerminal() {
		return bterr.ErrJobNotHideable
	}
	if r.hidden == nil {
		r.hidden = make(map[int64]bool)
	}
	r.hidden[id] = true
	return nil
}
