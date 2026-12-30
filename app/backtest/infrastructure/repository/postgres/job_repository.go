package postgres

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/lib/pq"

	"github.com/agoXQ/QuantLab/app/backtest/domain/backtestjob"
	bterr "github.com/agoXQ/QuantLab/app/backtest/domain/errors"
	"github.com/agoXQ/QuantLab/app/backtest/domain/valueobject"
)

// JobRepository persists BacktestJob aggregates in PostgreSQL.
type JobRepository struct {
	db *sql.DB
}

// NewJobRepository wires the repository against an existing *sql.DB.
func NewJobRepository(db *sql.DB) *JobRepository {
	return &JobRepository{db: db}
}

// Create inserts a new job and assigns the generated ID back onto the
// aggregate so the caller can reference it without an extra round trip.
func (r *JobRepository) Create(ctx context.Context, job *backtestjob.BacktestJob) error {
	return InsertJob(ctx, r.db, job)
}

func InsertJob(ctx context.Context, db interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}, job *backtestjob.BacktestJob) error {
	if job == nil {
		return bterr.ErrInvalidJob
	}
	cfgJSON, err := json.Marshal(job.Config)
	if err != nil {
		return fmt.Errorf("marshal config: %w", err)
	}
	const stmt = `
		INSERT INTO backtest_job (
			user_id, strategy_id, version_id, name, formula, universe,
			benchmark, data_version, initial_capital, start_date, end_date,
			status, error_message, config, created_at, started_at, finished_at,
			progress, formula_profile, daily_snapshot_id, indicator_revision, account_snapshot_id
		) VALUES (
			$1, $2, $3, $4, $5, $6,
			$7, $8, $9, $10, $11,
			$12, $13, $14, $15, $16, $17,
			$18, $19, $20, $21, $22
		) RETURNING id`
	var id int64
	err = db.QueryRowContext(ctx, stmt,
		nullableInt64(job.UserID),
		nullableInt64(job.StrategyID),
		nullableInt64(job.VersionID),
		nullableString(job.Name),
		job.Formula,
		pq.Array(job.Universe),
		nullableString(job.Benchmark),
		nullableString(job.DataVersion),
		job.InitialCapital,
		job.Range.Start,
		job.Range.End,
		string(job.Status),
		nullableString(job.ErrorMessage),
		cfgJSON,
		job.CreatedAt,
		job.StartedAt,
		job.FinishedAt,
		job.Progress, job.FormulaProfile, job.DailySnapshotID, job.IndicatorRevision, job.AccountSnapshotID,
	).Scan(&id)
	if err != nil {
		return fmt.Errorf("insert backtest_job: %w", err)
	}
	job.ID = id
	return nil
}

// Update writes back the mutable fields of a job. The persistent shape is
// append-only for trade / snapshot / report data, so Update only touches the
// row's lifecycle columns.
func (r *JobRepository) Update(ctx context.Context, job *backtestjob.BacktestJob) (result error) {
	defer func() {
		if result != nil && job != nil {
			deferFailure(job)
		}
	}()
	if job == nil || job.ID == 0 {
		return bterr.ErrInvalidJob
	}
	cfgJSON, err := json.Marshal(job.Config)
	if err != nil {
		return fmt.Errorf("marshal config: %w", err)
	}
	const stmt = `
		UPDATE backtest_job SET
			status        = $2,
			error_message = $3,
			config        = $4,
			started_at    = $5,
			finished_at   = $6,
			progress      = $7
		WHERE id = $1 AND (NOT $9 OR status='RUNNING') AND (NOT EXISTS(SELECT FROM backtest_dispatch WHERE job_id=$1)
 OR ($2='CANCELLED' AND status IN ('CREATED','QUEUED','RUNNING'))
 OR (status='RUNNING' AND $2 IN ('FAILED','RUNNING','COMPLETED') AND EXISTS(
 SELECT FROM backtest_dispatch WHERE job_id=$1 AND generation=$8 AND lease_until>clock_timestamp())))`
	db := writer(r.db)
	terminalBatch := (job.Generation > 0 || job.Config.SettlementVersion != "") && job.Status == valueobject.JobStatusCompleted
	if terminalBatch {
		if _, ok := ctx.Value(outputKey{}).(*sql.Tx); !ok {
			return bterr.ErrInvalidStateTransition
		}
		db = output(ctx, r.db)
	}
	res, err := db.ExecContext(ctx, stmt,
		job.ID,
		string(job.Status),
		nullableString(job.ErrorMessage),
		cfgJSON,
		job.StartedAt,
		job.FinishedAt,
		job.Progress, job.Generation, terminalBatch,
	)
	if err != nil {
		return fmt.Errorf("update backtest_job: %w", err)
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return bterr.ErrJobNotFound
	}
	if terminalBatch {
		return ctx.Value(outputKey{}).(*sql.Tx).Commit()
	}
	return nil
}

// Get loads a single job. Returns ErrJobNotFound when the row is absent.
func (r *JobRepository) Get(ctx context.Context, id int64) (*backtestjob.BacktestJob, error) {
	const q = `
		SELECT id, COALESCE(user_id, 0), COALESCE(strategy_id, 0), COALESCE(version_id, 0),
		       COALESCE(name, ''), formula, universe,
		       COALESCE(benchmark, ''), COALESCE(data_version, ''),
		       initial_capital, start_date, end_date,
		       status, COALESCE(error_message, ''), config,
		       created_at, started_at, finished_at, COALESCE(progress, 0), COALESCE(NULLIF(formula_profile, ''), 'quantlab_v1'), daily_snapshot_id, indicator_revision, account_snapshot_id
		FROM backtest_job WHERE id = $1`
	row := r.db.QueryRowContext(ctx, q, id)
	job, err := scanJob(row)
	if err == sql.ErrNoRows {
		return nil, bterr.ErrJobNotFound
	}
	if err != nil {
		return nil, err
	}
	return job, r.attachReplayMigrations(ctx, []*backtestjob.BacktestJob{job})
}

// List returns jobs filtered by the supplied query, newest first.
func (r *JobRepository) List(ctx context.Context, q backtestjob.ListQuery) ([]*backtestjob.BacktestJob, error) {
	conditions := []string{"NOT EXISTS (SELECT 1 FROM backtest_replay_migration m WHERE m.target_job_id=backtest_job.id)"}
	if q.VisibleOnly {
		conditions = append(conditions, "list_hidden_at IS NULL")
	}
	if q.ExecutableOnly {
		conditions = append(conditions, "NOT EXISTS(SELECT FROM backtest_dispatch WHERE job_id=backtest_job.id)")
		conditions = append(conditions, "formula_profile='tdx_daily_v1'")
	}
	args := []any{}
	if q.BeforeID > 0 {
		args = append(args, q.BeforeID)
		conditions = append(conditions, "id < $1")
	}
	if q.UserID != 0 {
		args = append(args, q.UserID)
		if q.OwnerOnly {
			conditions = append(conditions, fmt.Sprintf("user_id=$%d", len(args)))
		} else {
			conditions = append(conditions, fmt.Sprintf("(user_id = $%d OR user_id IS NULL)", len(args)))
		}
	}
	if q.StrategyID != 0 {
		args = append(args, q.StrategyID)
		conditions = append(conditions, fmt.Sprintf("strategy_id = $%d", len(args)))
	}
	if q.VersionID != 0 {
		args = append(args, q.VersionID)
		conditions = append(conditions, fmt.Sprintf("version_id = $%d", len(args)))
	}
	if q.Status != "" {
		args = append(args, string(q.Status))
		conditions = append(conditions, fmt.Sprintf("status = $%d", len(args)))
	}
	limit := q.Limit
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	args = append(args, limit)
	query := fmt.Sprintf(`
		SELECT id, COALESCE(user_id, 0), COALESCE(strategy_id, 0), COALESCE(version_id, 0),
		       COALESCE(name, ''), formula, universe,
		       COALESCE(benchmark, ''), COALESCE(data_version, ''),
		       initial_capital, start_date, end_date,
		       status, COALESCE(error_message, ''), config,
		       created_at, started_at, finished_at, COALESCE(progress, 0), COALESCE(NULLIF(formula_profile, ''), 'quantlab_v1'), daily_snapshot_id, indicator_revision, account_snapshot_id
		FROM backtest_job
		WHERE %s
		ORDER BY id DESC
		LIMIT $%d`, strings.Join(conditions, " AND "), len(args))

	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("query backtest_job: %w", err)
	}
	defer rows.Close()
	out := make([]*backtestjob.BacktestJob, 0)
	for rows.Next() {
		job, err := scanJob(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, job)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	return out, r.attachReplayMigrations(ctx, out)
}

// Count returns an exact ownership-scoped total without the List page
// limit. Legacy rows with a NULL user_id are deliberately excluded from
// user profile totals because they cannot be attributed to any account.
func (r *JobRepository) Count(ctx context.Context, q backtestjob.ListQuery) (int64, error) {
	conditions := []string{"NOT EXISTS (SELECT 1 FROM backtest_replay_migration m WHERE m.target_job_id=backtest_job.id)"}
	if q.VisibleOnly {
		conditions = append(conditions, "list_hidden_at IS NULL")
	}
	if q.ExecutableOnly {
		conditions = append(conditions, "formula_profile='tdx_daily_v1'")
	}
	args := []any{}
	if q.UserID != 0 {
		args = append(args, q.UserID)
		conditions = append(conditions, fmt.Sprintf("user_id = $%d", len(args)))
	}
	if q.StrategyID != 0 {
		args = append(args, q.StrategyID)
		conditions = append(conditions, fmt.Sprintf("strategy_id = $%d", len(args)))
	}
	if q.VersionID != 0 {
		args = append(args, q.VersionID)
		conditions = append(conditions, fmt.Sprintf("version_id = $%d", len(args)))
	}
	if q.Status != "" {
		args = append(args, string(q.Status))
		conditions = append(conditions, fmt.Sprintf("status = $%d", len(args)))
	}
	query := fmt.Sprintf(`SELECT COUNT(*) FROM backtest_job WHERE %s`, strings.Join(conditions, " AND "))
	var count int64
	if err := r.db.QueryRowContext(ctx, query, args...).Scan(&count); err != nil {
		return 0, fmt.Errorf("count backtest_job: %w", err)
	}
	return count, nil
}

// DashboardMetrics counts jobs that actually started, not merely queued jobs.
func (r *JobRepository) DashboardMetrics(ctx context.Context, activeSince, todayStart, tomorrowStart time.Time) (int64, int64, error) {
	const query = `SELECT COUNT(DISTINCT strategy_id) FILTER (WHERE strategy_id > 0 AND started_at >= $1),
		COUNT(*) FILTER (WHERE started_at >= $2 AND started_at < $3)
		FROM backtest_job WHERE started_at >= $1 AND started_at < $3`
	var active, today int64
	if err := r.db.QueryRowContext(ctx, query, activeSince, todayStart, tomorrowStart).Scan(&active, &today); err != nil {
		return 0, 0, fmt.Errorf("dashboard backtest metrics: %w", err)
	}
	return active, today, nil
}

// scannable lets scanJob accept both *sql.Row and *sql.Rows.
type scannable interface {
	Scan(dest ...any) error
}

func scanJob(row scannable) (*backtestjob.BacktestJob, error) {
	var (
		job        backtestjob.BacktestJob
		universe   pq.StringArray
		statusStr  string
		startedAt  sql.NullTime
		finishedAt sql.NullTime
		cfgJSON    []byte
	)
	err := row.Scan(
		&job.ID,
		&job.UserID, &job.StrategyID, &job.VersionID,
		&job.Name, &job.Formula, &universe,
		&job.Benchmark, &job.DataVersion,
		&job.InitialCapital, &job.Range.Start, &job.Range.End,
		&statusStr, &job.ErrorMessage, &cfgJSON,
		&job.CreatedAt, &startedAt, &finishedAt,
		&job.Progress, &job.FormulaProfile, &job.DailySnapshotID, &job.IndicatorRevision, &job.AccountSnapshotID,
	)
	if err != nil {
		return nil, err
	}
	job.Universe = []string(universe)
	job.Status = valueobject.JobStatus(statusStr)
	if startedAt.Valid {
		t := startedAt.Time
		job.StartedAt = &t
	}
	if finishedAt.Valid {
		t := finishedAt.Time
		job.FinishedAt = &t
	}
	if len(cfgJSON) > 0 {
		if err := json.Unmarshal(cfgJSON, &job.Config); err != nil {
			return nil, fmt.Errorf("unmarshal config: %w", err)
		}
	}
	return &job, nil
}

func nullableInt64(v int64) any {
	if v == 0 {
		return nil
	}
	return v
}

func nullableString(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// Checkpoint uses a separate short transaction. No derived report rows or
// strategy inputs are published by a progress update.
func (r *JobRepository) Checkpoint(ctx context.Context, j *backtestjob.BacktestJob) error {
	raw, err := json.Marshal(j.Config.Execution)
	if err != nil {
		return err
	}
	_, err = r.db.ExecContext(ctx, `UPDATE backtest_job j SET config=jsonb_set(j.config,'{execution}',$3::jsonb),
 progress=least(0.99,greatest(j.progress,$4)) FROM backtest_dispatch d WHERE j.id=$1 AND d.job_id=j.id
 AND j.status='RUNNING' AND d.generation=$2 AND d.lease_until>clock_timestamp()`, j.ID, j.Generation, raw, j.Progress)
	return err
}

// PollOutput reads committed cancellation on the existing READ COMMITTED
// transaction. A separate progress write must never wait for that connection
// or hold a row lock in the output transaction.
func (r *JobRepository) PollOutput(ctx context.Context, j *backtestjob.BacktestJob, progress float64) (bool, error) {
	tx, ok := ctx.Value(outputKey{}).(*sql.Tx)
	if !ok {
		return false, bterr.ErrInvalidStateTransition
	}
	var status string
	if err := tx.QueryRowContext(ctx, "select status from backtest_job where id=$1", j.ID).Scan(&status); err != nil {
		return false, err
	}
	if status == string(valueobject.JobStatusCancelled) {
		return true, nil
	}
	if progress <= j.Progress {
		return false, nil
	}
	j.Progress = progress
	stats := r.db.Stats()
	if stats.MaxOpenConnections > 0 && stats.InUse >= stats.MaxOpenConnections {
		return false, nil
	}
	short, cancel := context.WithTimeout(ctx, 250*time.Millisecond)
	defer cancel()
	if j.Generation > 0 {
		_ = r.Checkpoint(short, j)
	} else {
		_, _ = r.db.ExecContext(short, `update backtest_job set progress=greatest(progress,$2)
 where id=$1 and status='RUNNING' and not exists(select from backtest_dispatch where job_id=$1)`, j.ID, progress)
	}
	return false, nil
}
