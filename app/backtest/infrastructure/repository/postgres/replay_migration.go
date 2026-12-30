package postgres

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"database/sql/driver"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/agoXQ/QuantLab/app/backtest/domain/backtestjob"
	"github.com/agoXQ/QuantLab/app/backtest/domain/portfolio"
	"github.com/agoXQ/QuantLab/app/backtest/domain/valueobject"
	"github.com/lib/pq"
)

// RecordReplayArchive registers original execution input obtained from a
// trusted retained archive. It never reads prices from a current provider.
func (r *JobRepository) RecordReplayArchive(ctx context.Context, source *backtestjob.BacktestJob, archive backtestjob.ReplayArchive) error {
	if !archive.OriginalCreatedAt.Equal(source.CreatedAt) || len(archive.Calendar) == 0 {
		return fmt.Errorf("archive lacks original job time or trading calendar")
	}
	switch archive.Adjustment {
	case "pre", "post", "none":
	default:
		return fmt.Errorf("archive lacks original adjustment")
	}
	days := make(map[string]bool)
	covered := false
	for i, d := range archive.Calendar {
		day := d.Format(time.DateOnly)
		if d.IsZero() || days[day] || i > 0 && !archive.Calendar[i-1].Before(d) {
			return fmt.Errorf("invalid original trading calendar")
		}
		days[day] = true
		covered = covered || !d.Before(source.Range.Start) && !d.After(source.Range.End)
	}
	if !covered || len(source.Universe) == 0 || archive.SourceJobID != source.ID || archive.UserID != source.UserID || archive.DataVersion != source.DataVersion {
		return fmt.Errorf("original archive does not match the source job")
	}
	for _, code := range source.Universe {
		bars, known := archive.Bars[code]
		if !known || len(bars) == 0 {
			return fmt.Errorf("archive does not cover original universe")
		}
		for i, bar := range bars {
			if !days[bar.TradeDate.Format(time.DateOnly)] || bar.StockCode != code || bar.TradeDate.IsZero() || i > 0 && !bars[i-1].TradeDate.Before(bar.TradeDate) {
				return fmt.Errorf("archive bars have inconsistent identity or order")
			}
		}
	}
	raw, err := json.Marshal(archive)
	if err != nil {
		return err
	}
	hash := sha256.Sum256(raw)
	var recorded string
	err = r.db.QueryRowContext(ctx, `
		INSERT INTO backtest_replay_archive (source_job_id,archive,fingerprint) VALUES ($1,$2,$3)
		ON CONFLICT (source_job_id) DO UPDATE SET fingerprint=backtest_replay_archive.fingerprint
		RETURNING fingerprint`, source.ID, raw, hex.EncodeToString(hash[:])).Scan(&recorded)
	if err == nil && recorded != hex.EncodeToString(hash[:]) {
		return fmt.Errorf("a different original archive already exists")
	}
	return err
}

func (r *JobRepository) PendingReplaySources(ctx context.Context, limit int) ([]int64, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT j.id FROM backtest_job j LEFT JOIN backtest_replay_migration m ON m.source_job_id=j.id
		WHERE j.formula_profile IN ('','quantlab_v1')
		  AND m.source_job_id IS NULL
 ORDER BY j.id LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

func (r *JobRepository) ArchivedInput(ctx context.Context, targetID int64) (*backtestjob.ReplayArchive, error) {
	var raw []byte
	var fingerprint string
	err := r.db.QueryRowContext(ctx, `
		SELECT a.archive,a.fingerprint FROM backtest_replay_migration m
		JOIN backtest_job source ON source.id=m.source_job_id
 JOIN backtest_job target ON target.id=m.target_job_id
 LEFT JOIN backtest_replay_archive a ON a.source_job_id=m.source_job_id
 AND source.user_id=target.user_id AND (a.archive->>'user_id')::bigint=target.user_id
		WHERE m.target_job_id=$1`, targetID).Scan(&raw, &fingerprint)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var archive backtestjob.ReplayArchive
	if err := json.Unmarshal(raw, &archive); err != nil {
		return nil, fmt.Errorf("original replay archive unavailable: %w", err)
	}
	canonical, err := json.Marshal(archive)
	if err != nil {
		return nil, err
	}
	hash := sha256.Sum256(canonical)
	if hex.EncodeToString(hash[:]) != fingerprint {
		return nil, fmt.Errorf("original replay archive checksum mismatch")
	}
	return &archive, nil
}

// MigrateReplaySource serializes each source migration. The target gets its
// exact persisted inputs from the source, while its state starts at QUEUED.
func (r *JobRepository) MigrateReplaySource(ctx context.Context, sourceID int64, checkedReason string) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var profile, sourceStatus string
	var owner int64
	var hasArchive, ownerMatches bool
	err = tx.QueryRowContext(ctx, `
		SELECT j.formula_profile,j.status,COALESCE(j.user_id,0),a.source_job_id IS NOT NULL,
 COALESCE((a.archive->>'user_id')::bigint=j.user_id,false)
		FROM backtest_job j LEFT JOIN backtest_replay_archive a ON a.source_job_id=j.id
		WHERE j.id=$1 FOR UPDATE OF j`, sourceID).Scan(&profile, &sourceStatus, &owner, &hasArchive, &ownerMatches)
	if err != nil {
		return err
	}
	if profile != "" && profile != "quantlab_v1" {
		return nil
	}
	var existing sql.NullInt64
	err = tx.QueryRowContext(ctx, `SELECT target_job_id FROM backtest_replay_migration WHERE source_job_id=$1`, sourceID).Scan(&existing)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if existing.Valid {
		return nil
	}

	reason := checkedReason
	switch {
	case sourceStatus == string(valueobject.JobStatusCancelled):
		reason = "cancelled"
	case owner <= 0:
		reason = "missing_original_input"
	case !hasArchive:
		reason = "snapshot_unverifiable"
	case !ownerMatches:
		reason = "permission_denied"
	}
	if sourceStatus == string(valueobject.JobStatusRunning) {
		if _, err := tx.ExecContext(ctx, `UPDATE backtest_job SET status='FAILED',finished_at=now(),error_message='interrupted before profile migration' WHERE id=$1 AND status='RUNNING'`, sourceID); err != nil {
			return err
		}
	}
	var targetID sql.NullInt64
	if reason == "" {
		err = tx.QueryRowContext(ctx, `
			INSERT INTO backtest_job(user_id,strategy_id,version_id,name,formula,universe,
				benchmark,data_version,initial_capital,start_date,end_date,status,config,
				formula_profile,daily_snapshot_id,indicator_revision,account_snapshot_id)
			SELECT user_id,strategy_id,version_id,name,formula,universe,benchmark,data_version,
				initial_capital,start_date,end_date,'QUEUED',config,'tdx_daily_v1',
				daily_snapshot_id,indicator_revision,account_snapshot_id
			FROM backtest_job WHERE id=$1 RETURNING id`, sourceID).Scan(&targetID)
		if err != nil {
			return err
		}
	}
	_, err = tx.ExecContext(ctx, `
		INSERT INTO backtest_replay_migration(source_job_id,target_job_id,reason) VALUES ($1,$2,$3)
		ON CONFLICT (source_job_id) DO UPDATE SET target_job_id=EXCLUDED.target_job_id,reason=EXCLUDED.reason
	`, sourceID, targetID, reason)
	if err != nil {
		return err
	}
	return tx.Commit()
}

func (r *JobRepository) attachReplayMigrations(ctx context.Context, jobs []*backtestjob.BacktestJob) error {
	if len(jobs) == 0 {
		return nil
	}
	ids := make([]int64, 0, len(jobs))
	byID := make(map[int64]*backtestjob.BacktestJob, len(jobs))
	for _, job := range jobs {
		ids = append(ids, job.ID)
		byID[job.ID] = job
	}
	rows, err := r.db.QueryContext(ctx, `
		SELECT m.source_job_id,COALESCE(m.target_job_id,0),CASE WHEN target.status='FAILED' THEN 'execution_failed' ELSE m.reason END,
		CASE
			WHEN target.status='COMPLETED' THEN 'succeeded'
			WHEN target.status IS NOT NULL THEN lower(target.status)
			WHEN m.reason='cancelled' THEN 'cancelled'
			WHEN m.reason<>'' THEN 'blocked'
			ELSE 'pending'
		END
		FROM backtest_replay_migration m
		JOIN backtest_job source ON source.id=m.source_job_id
 LEFT JOIN backtest_job target ON target.id=m.target_job_id
 WHERE (m.source_job_id=ANY($1) OR m.target_job_id=ANY($1))
 AND (m.target_job_id IS NULL OR source.user_id=target.user_id)`, pq.Array(ids))
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		m := new(backtestjob.ReplayMigration)
		if err := rows.Scan(&m.SourceJobID, &m.TargetJobID, &m.Reason, &m.Status); err != nil {
			return err
		}
		if job := byID[m.SourceJobID]; job != nil {
			job.ReplayMigration = m
		}
		if job := byID[m.TargetJobID]; job != nil {
			job.ReplayMigration = m
		}
	}
	return rows.Err()
}

// ClaimRun makes duplicate deliveries harmless across service processes.
func (r *JobRepository) ClaimRun(ctx context.Context, job *backtestjob.BacktestJob) (bool, error) {
	// Reject an unsupported worker version before touching the queue. Match
	// the persisted version atomically with the status transition below.
	version := job.Config.SettlementVersion
	if version != "" && version != portfolio.CashVersion {
		return false, nil
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	result, err := tx.ExecContext(ctx, `
		UPDATE backtest_job SET status='RUNNING',started_at=$2,finished_at=NULL,error_message=NULL,progress=0
		WHERE id=$1 AND status IN ('CREATED','QUEUED')
 AND coalesce(config->>'settlement_version','')=$3
 `, job.ID, job.StartedAt, version)
	if err != nil {
		return false, err
	}
	n, err := result.RowsAffected()
	if err != nil || n != 1 {
		return false, err
	}
	err = tx.QueryRowContext(ctx, "UPDATE backtest_dispatch SET generation=generation+1,lease_until=clock_timestamp()+interval '60 seconds',due=NULL WHERE job_id=$1 RETURNING generation", job.ID).Scan(&job.Generation)
	if err != nil && err != sql.ErrNoRows {
		return false, err
	}
	if job.Config.SettlementVersion != "" {
		var partial bool
		if e := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM backtest_trade WHERE job_id=$1
 UNION ALL SELECT 1 FROM backtest_order WHERE job_id=$1
 UNION ALL SELECT 1 FROM backtest_portfolio_snapshot WHERE job_id=$1
 UNION ALL SELECT 1 FROM backtest_report WHERE job_id=$1
 UNION ALL SELECT 1 FROM backtest_explain_log WHERE job_id=$1)`, job.ID).Scan(&partial); e != nil {
			return false, e
		}
		if partial {
			if _, e := tx.ExecContext(ctx, "UPDATE backtest_job SET status='FAILED',error_message='INCOMPLETE_OUTPUT',finished_at=clock_timestamp() WHERE id=$1", job.ID); e != nil {
				return false, e
			}
			if e := tx.Commit(); e != nil {
				return false, e
			}
			return false, errors.New("incomplete prior settlement output")
		}
	} else if job.Config.DecisionPolicy != nil || (job.ReplayMigration != nil && job.ReplayMigration.TargetJobID == job.ID) {
		for _, table := range []string{"backtest_trade", "backtest_order", "backtest_portfolio_snapshot", "backtest_report", "backtest_explain_log"} {
			if _, err := tx.ExecContext(ctx, `DELETE FROM `+table+` WHERE job_id=$1`, job.ID); err != nil {
				return false, err
			}
		}
	}
	return true, tx.Commit()
}

// NextReplayDelivery suppresses duplicate submissions during an active run.
// An interrupted running job is also delivered so the worker can recover it.
func (r *JobRepository) NextReplayDelivery(ctx context.Context) (int64, error) {
	var id int64
	err := r.db.QueryRowContext(ctx, `SELECT j.id FROM backtest_job j JOIN backtest_replay_migration m ON m.target_job_id=j.id
 JOIN backtest_job src ON src.id=m.source_job_id AND src.user_id=j.user_id
 WHERE j.status IN ('RUNNING','QUEUED') AND pg_try_advisory_xact_lock(674029083)
 ORDER BY (j.status='RUNNING') DESC,j.id LIMIT 1`).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	return id, err
}

// ProcessQueuedReplay limits migrated backtests to one run across workers.
// The session lock lets a replacement process recover after an unclean exit.
func (r *JobRepository) ProcessQueuedReplay(ctx context.Context, id int64, run func(context.Context, int64) error) error {
	conn, err := r.db.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	var locked bool
	if err := conn.QueryRowContext(ctx, `SELECT pg_try_advisory_lock(674029083)`).Scan(&locked); err != nil || !locked {
		return err
	}
	defer func() {
		unlockCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		if _, err := conn.ExecContext(unlockCtx, `SELECT pg_advisory_unlock(674029083)`); err != nil {
			_ = conn.Raw(func(any) error { return driver.ErrBadConn })
		}
	}()
	if _, err := conn.ExecContext(ctx, `
		UPDATE backtest_job j SET status='FAILED', finished_at=now(), error_message='interrupted historical replay'
		FROM backtest_replay_migration m WHERE m.target_job_id=j.id AND j.status='RUNNING'
	`); err != nil {
		return err
	}
	var queued bool
	err = conn.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM backtest_job j JOIN backtest_replay_migration m ON m.target_job_id=j.id WHERE j.id=$1 AND j.status='QUEUED')`, id).Scan(&queued)
	if err != nil || !queued {
		return err
	}
	return run(ctx, id)
}
