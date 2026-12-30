package postgres

import (
	"context"
	"database/sql"
	"errors"
	"github.com/agoXQ/QuantLab/app/backtest/domain/backtestjob"
	"time"
)

// A queue entry is a wakeup. Only ClaimRun transfers ownership. If an
// execution disappears, an uncommitted output transaction cannot be resumed.
func (r *JobRepository) NextDelivery(ctx context.Context) (int64, error) {
	r.recoverFailures(ctx)
	tx, e := r.db.BeginTx(ctx, nil)
	if e != nil {
		return 0, e
	}
	defer tx.Rollback()
	// Output foreign keys hold KEY SHARE on the parent. A status-only lock
	// must be compatible with those writes so a stale worker can be fenced.
	_, e = tx.ExecContext(ctx, `WITH expired AS (
 SELECT j.id FROM backtest_dispatch d JOIN backtest_job j ON j.id=d.job_id
 WHERE j.status='RUNNING' AND d.lease_until<=clock_timestamp()
 FOR NO KEY UPDATE OF j,d SKIP LOCKED)
 UPDATE backtest_job j SET status='FAILED',finished_at=clock_timestamp(),error_message='WORKER_LEASE_EXPIRED',progress=least(progress,0.99),
 config=jsonb_set(config,'{execution}',coalesce(config->'execution','{}'::jsonb) || jsonb_build_object('error_code','WORKER_LEASE_EXPIRED','diagnostic_id',gen_random_uuid()::text))
 FROM expired WHERE j.id=expired.id`)
	if e != nil {
		return 0, e
	}
	var id int64
	e = tx.QueryRowContext(ctx, `SELECT j.id FROM backtest_job j JOIN backtest_dispatch d ON j.id=d.job_id WHERE j.status IN ('CREATED','QUEUED') AND due<=now() ORDER BY due,j.id LIMIT 1 FOR UPDATE OF j,d SKIP LOCKED`).Scan(&id)
	if e == sql.ErrNoRows {
		return 0, tx.Commit()
	}
	if e != nil {
		return 0, e
	}
	if _, e = tx.ExecContext(ctx, "UPDATE backtest_job SET status='QUEUED' WHERE id=$1", id); e != nil {
		return 0, e
	}
	if _, e = tx.ExecContext(ctx, "UPDATE backtest_dispatch SET due=now()+interval '15 seconds' WHERE job_id=$1", id); e != nil {
		return 0, e
	}
	return id, tx.Commit()
}

type outputKey struct{}
type batch struct {
	*sql.Tx
	shared bool
}

func (t batch) Commit() error {
	if t.shared {
		return nil
	}
	return t.Tx.Commit()
}
func (t batch) Rollback() error {
	if t.shared {
		return nil
	}
	return t.Tx.Rollback()
}
func beginBatch(ctx context.Context, db *sql.DB) (batch, error) {
	if tx, ok := ctx.Value(outputKey{}).(*sql.Tx); ok {
		return batch{tx, true}, nil
	}
	t, e := db.BeginTx(ctx, nil)
	return batch{t, false}, e
}

type writer interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
}

func output(ctx context.Context, db *sql.DB) writer {
	if tx, ok := ctx.Value(outputKey{}).(*sql.Tx); ok {
		return tx
	}
	return db
}
func (r *JobRepository) Renew(ctx context.Context, id, generation int64) error {
	res, e := r.db.ExecContext(ctx, `UPDATE backtest_dispatch d SET lease_until=clock_timestamp()+interval '60 seconds'
 FROM backtest_job j WHERE j.id=d.job_id AND j.status='RUNNING' AND d.job_id=$1 AND generation=$2 AND lease_until>clock_timestamp()`, id, generation)
	if e != nil {
		return e
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return errors.New("execution lease lost")
	}
	return nil
}

// All derived rows stay invisible until the owning generation commits the
// COMPLETED transition. A lost lease, cancellation or crash rolls them back.
func (r *JobRepository) BeginOutput(parent context.Context, j *backtestjob.BacktestJob) (context.Context, func(), error) {
	ctx, cancel := context.WithCancel(parent)
	tx, e := r.db.BeginTx(ctx, nil)
	if e != nil {
		cancel()
		return nil, nil, e
	}
	// Direct database runs have an atomic output transaction but no lease.
	if j.Generation == 0 {
		return context.WithValue(ctx, outputKey{}, tx), func() { tx.Rollback(); cancel() }, nil
	}
	go func(id, generation int64) {
		tick := time.NewTicker(15 * time.Second)
		defer tick.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-tick.C:
				c, stop := context.WithTimeout(ctx, 5*time.Second)
				err := r.Renew(c, id, generation)
				stop()
				if err != nil {
					cancel()
					return
				}
			}
		}
	}(j.ID, j.Generation)
	return context.WithValue(ctx, outputKey{}, tx), func() { cancel(); tx.Rollback() }, nil
}
