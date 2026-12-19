package frozen

import (
	"context"
	"os"
	"time"
)

// A missing/invalid retention setting must not expire potentially retryable inputs.
func RetrySeconds() int64 {
	ttl, e := time.ParseDuration(os.Getenv("QL_REPLAY_RETRY_TTL"))
	if e != nil || ttl < time.Second {
		return 0
	}
	return int64(ttl / time.Second)
}

// Collect bounds each transaction. A missing command receipt cannot prove that
// a preview expired unused: its command may still be in the MCP outbox.
func (s Store) Collect(ctx context.Context) error {
	tx, e := s.DB.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	if ttl := RetrySeconds(); ttl > 0 {
		_, e = tx.ExecContext(ctx, `WITH expired AS (
 SELECT r.subject_id,j.id FROM replay_ref r JOIN backtest_job j ON j.id::text=r.subject_id
 WHERE r.kind='job' AND j.status='FAILED' AND j.finished_at<=now()-$1::bigint*interval '1 second'
 LIMIT 64 FOR UPDATE OF r SKIP LOCKED
 ), removed AS (
 DELETE FROM replay_ref r USING expired e WHERE r.kind='job' AND r.subject_id=e.subject_id RETURNING e.id)
 UPDATE backtest_preflight p SET body=NULL FROM backtest_command_receipt c JOIN removed x ON x.id=c.job_id WHERE p.command_id=c.command_id`, ttl)
		if e != nil {
			return e
		}
	}
	for _, q := range []string{
		`WITH eligible AS (
 SELECT r.subject_id FROM replay_ref r JOIN backtest_job j ON j.id::text=r.subject_id
 WHERE r.kind='job' AND j.status IN ('COMPLETED','CANCELLED')
 LIMIT 64 FOR UPDATE OF r SKIP LOCKED)
 DELETE FROM replay_ref r USING eligible e WHERE r.kind='job' AND r.subject_id=e.subject_id`,
		`UPDATE backtest_preflight p SET body=NULL FROM backtest_command_receipt c JOIN backtest_job j ON j.id=c.job_id
 WHERE p.command_id=c.command_id AND p.body IS NOT NULL AND j.status IN ('COMPLETED','CANCELLED')`,
		`DELETE FROM replay_ref r USING backtest_preflight p, backtest_command_receipt c
 WHERE r.kind='preview' AND r.subject_id=p.id::text AND c.command_id=p.command_id AND c.reason<>''`,
		`WITH candidates AS (SELECT snapshot_id FROM replay_manifest m WHERE NOT EXISTS(SELECT FROM replay_ref r WHERE r.snapshot_id=m.snapshot_id)
 LIMIT 16 FOR UPDATE SKIP LOCKED)
 UPDATE replay_manifest m SET state='retiring' FROM candidates c WHERE c.snapshot_id=m.snapshot_id`,
		`DELETE FROM replay_manifest m WHERE state='retiring' AND NOT EXISTS(SELECT FROM replay_ref r WHERE r.snapshot_id=m.snapshot_id)`,
		`WITH orphan AS (SELECT digest FROM replay_block b WHERE NOT EXISTS(SELECT FROM replay_part p WHERE p.digest=b.digest)
 LIMIT 256 FOR UPDATE SKIP LOCKED)
 DELETE FROM replay_block b USING orphan o WHERE b.digest=o.digest`,
	} {
		if _, e = tx.ExecContext(ctx, q); e != nil {
			return e
		}
	}
	return tx.Commit()
}
