package frozen

import (
	"context"
	"database/sql"
	"encoding/json"
	job "github.com/agoXQ/QuantLab/app/backtest/domain/backtestjob"
	"github.com/lib/pq"
	"log"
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
	ttl := RetrySeconds()
	if e = compactJobs(ctx, tx, ttl); e != nil {
		return e
	}
	if ttl > 0 {
		_, e = tx.ExecContext(ctx, `WITH expired AS (
 SELECT r.subject_id,j.id FROM replay_ref r JOIN backtest_job j ON j.id::text=r.subject_id
 WHERE r.kind='job' AND j.status='FAILED' AND j.finished_at<=now()-$1::bigint*interval '1 second'
 AND NOT EXISTS (
 SELECT FROM backtest_command_receipt c JOIN backtest_preflight p ON p.command_id=c.command_id
 WHERE c.job_id=j.id AND c.owner_id=j.user_id AND p.delivery=2 AND c.action='backtest_run' AND c.reason='')
 LIMIT 64 FOR UPDATE OF r SKIP LOCKED
 ), removed AS (
 DELETE FROM replay_ref r USING expired e WHERE r.kind='job' AND r.subject_id=e.subject_id RETURNING e.id)
 UPDATE backtest_preflight p SET body=NULL FROM backtest_command_receipt c JOIN removed x ON x.id=c.job_id WHERE p.command_id=c.command_id`, ttl)
		if e != nil {
			return e
		}
	}
	for _, q := range []string{
		// Delivery 1 has never been activated on the MCP side. No in-flight
		// command can refer to it. Delivery 2 must wait for a durable fence.
		`WITH eligible AS (
 SELECT id FROM backtest_preflight WHERE delivery=1 AND command_id IS NULL
 AND body IS NOT NULL AND expires_at<=clock_timestamp() ORDER BY expires_at
 LIMIT 64 FOR UPDATE SKIP LOCKED
 ), released AS (
 UPDATE backtest_preflight p SET body=NULL FROM eligible e WHERE p.id=e.id RETURNING p.id
 ) DELETE FROM replay_ref r USING released e WHERE r.kind='preview' AND r.subject_id=e.id::text`,
		`WITH rejected AS (
 SELECT p.id FROM backtest_preflight p JOIN backtest_command_receipt c
 ON c.command_id=p.command_id AND c.owner_id=p.owner_id
 WHERE p.delivery=2 AND c.action='backtest_run' AND c.reason<>'' AND p.body IS NOT NULL
 LIMIT 64 FOR UPDATE OF p SKIP LOCKED
 ) UPDATE backtest_preflight p SET body=NULL FROM rejected x WHERE p.id=x.id`,
		`WITH eligible AS (
 SELECT r.subject_id FROM replay_ref r JOIN backtest_job j ON j.id::text=r.subject_id
 WHERE r.kind='job' AND j.status IN ('COMPLETED','CANCELLED')
 AND NOT EXISTS (
 SELECT FROM backtest_command_receipt c JOIN backtest_preflight p ON p.command_id=c.command_id
 WHERE c.job_id=j.id AND c.owner_id=j.user_id AND p.delivery=2 AND c.action='backtest_run' AND c.reason='')
 LIMIT 64 FOR UPDATE OF r SKIP LOCKED)
 DELETE FROM replay_ref r USING eligible e WHERE r.kind='job' AND r.subject_id=e.subject_id`,
		`UPDATE backtest_preflight p SET body=NULL FROM backtest_command_receipt c JOIN backtest_job j ON j.id=c.job_id
 WHERE p.command_id=c.command_id AND p.delivery=0 AND p.body IS NOT NULL AND j.status IN ('COMPLETED','CANCELLED')`,
		`DELETE FROM replay_ref r USING backtest_preflight p, backtest_command_receipt c
 WHERE r.kind='preview' AND r.subject_id=p.id::text AND c.command_id=p.command_id AND c.reason<>'' AND (p.delivery=0 OR (p.delivery=2 AND c.owner_id=p.owner_id AND c.action='backtest_run'))`,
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

// Keep the receipt and the small report projection. Only a signed new
// preview can opt a task into compaction. Legacy jobs stay on the old path.
// A retry or command can hold the reference independently of the job.
// Skip busy references, but still process a task whose ref is already gone.
func compactJobs(ctx context.Context, tx *sql.Tx, ttl int64) error {
	rows, err := tx.QueryContext(ctx, `WITH candidates AS MATERIALIZED (
 SELECT j.id,j.config FROM backtest_job j
 JOIN backtest_command_receipt c ON c.job_id=j.id AND c.owner_id=j.user_id AND c.reason='' AND c.action='backtest_run'
 JOIN backtest_preflight p ON p.command_id=c.command_id AND p.owner_id=j.user_id
 WHERE p.delivery=2 AND (j.status IN ('CANCELLED','COMPLETED') OR
 (j.status='FAILED' AND $1::bigint>0 AND j.finished_at<=now()-$1::bigint*interval '1 second'))
 AND (p.body IS NOT NULL OR j.config ?| ARRAY['verified_sessions','replay_data']
 OR EXISTS (SELECT FROM replay_ref r WHERE r.kind='job' AND r.subject_id=j.id::text))
 LIMIT 64 FOR UPDATE OF j,p SKIP LOCKED)
 SELECT j.id,j.config FROM candidates j
 WHERE NOT EXISTS (SELECT FROM replay_ref r WHERE r.kind='job' AND r.subject_id=j.id::text)
 OR EXISTS (SELECT FROM replay_ref r WHERE r.kind='job' AND r.subject_id=j.id::text
 FOR UPDATE OF r SKIP LOCKED)`, ttl)
	if err != nil {
		return err
	}
	defer rows.Close()
	var ids []int64
	for rows.Next() {
		var id int64
		var raw []byte
		if err = rows.Scan(&id, &raw); err != nil {
			return err
		}
		var c job.Config
		if json.Unmarshal(raw, &c) != nil || c.Evidence == nil || !c.EvidenceValid() {
			log.Printf("backtest retention: invalid report evidence for job %d", id)
			continue
		}
		ids = append(ids, id)
	}
	if err = rows.Err(); err != nil || len(ids) == 0 {
		return err
	}
	_, err = tx.ExecContext(ctx, `WITH cleaned AS (
 UPDATE backtest_job SET config=config-'verified_sessions'-'replay_data'
 WHERE id=ANY($1::bigint[]) RETURNING id,user_id
 ), released AS (
 UPDATE backtest_preflight p SET body=NULL FROM backtest_command_receipt c JOIN cleaned j
 ON j.id=c.job_id AND j.user_id=c.owner_id WHERE p.command_id=c.command_id AND p.delivery=2 AND c.reason='' AND c.action='backtest_run')
 DELETE FROM replay_ref r USING cleaned j WHERE r.kind='job' AND r.subject_id=j.id::text`, pq.Array(ids))
	return err
}
