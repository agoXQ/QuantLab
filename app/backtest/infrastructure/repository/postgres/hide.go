package postgres

import (
	"context"
	"database/sql"

	bterr "github.com/agoXQ/QuantLab/app/backtest/domain/errors"
	"github.com/agoXQ/QuantLab/app/backtest/domain/valueobject"
)

// Hide locks the source before its replay, in the same order as migration.
// Neither execution state nor the archived report is modified.
func (r *JobRepository) Hide(ctx context.Context, id, owner int64) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var uid int64
	var state valueobject.JobStatus
	var hidden bool
	err = tx.QueryRowContext(ctx, "SELECT coalesce(user_id,0),status,list_hidden_at IS NOT NULL FROM backtest_job WHERE id=$1 FOR UPDATE", id).Scan(&uid, &state, &hidden)
	if err == sql.ErrNoRows {
		return bterr.ErrJobNotFound
	}
	if err != nil {
		return err
	}
	if owner <= 0 || uid != owner {
		return bterr.ErrJobOwner
	}
	if hidden {
		return nil
	}
	if !state.IsTerminal() {
		return bterr.ErrJobNotHideable
	}
	var target sql.NullInt64
	var internal, pending bool
	err = tx.QueryRowContext(ctx, `SELECT (SELECT target_job_id FROM backtest_replay_migration WHERE source_job_id=$1),
 EXISTS(SELECT FROM backtest_replay_migration WHERE target_job_id=$1),
 EXISTS(SELECT FROM backtest_replay_migration WHERE source_job_id=$1 AND target_job_id IS NULL AND reason='')`, id).Scan(&target, &internal, &pending)
	if err != nil {
		return err
	}
	if internal || pending {
		return bterr.ErrJobNotHideable
	}
	if target.Valid {
		err = tx.QueryRowContext(ctx, "SELECT status FROM backtest_job WHERE id=$1 AND user_id=$2 FOR UPDATE", target.Int64, owner).Scan(&state)
		if err == sql.ErrNoRows {
			return bterr.ErrJobNotHideable
		}
		if err != nil {
			return err
		}
		if !state.IsTerminal() {
			return bterr.ErrJobNotHideable
		}
	}
	if _, err = tx.ExecContext(ctx, "UPDATE backtest_job SET list_hidden_at=now() WHERE id=$1", id); err != nil {
		return err
	}
	return tx.Commit()
}
