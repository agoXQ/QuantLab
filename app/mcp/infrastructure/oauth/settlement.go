package oauth

import (
	"context"
	"database/sql"
	"errors"
)

type Terminal struct {
	Command                string
	Owner, Job, Generation int64
	Status, Cause          string
	Started                bool
}

func (t Terminal) decision() string {
	switch t.Status {
	case "COMPLETED":
		return "consumed"
	case "CANCELLED":
		if t.Started {
			return "consumed"
		}
		return "released"
	case "FAILED":
		switch t.Cause {
		case "INPUT_SNAPSHOT_CHANGED", "INPUT_SNAPSHOT_UNAVAILABLE", "INPUT_INTEGRITY_FAILED", "MARKET_DATA_READ_FAILED", "WORKER_LEASE_EXPIRED", "DATABASE_UNAVAILABLE", "RESULT_PERSIST_FAILED":
			return "released"
		}
	}
	return "pending"
}

// Settle never changes period, grant or configured limits. The ledger row
// serializes duplicate deliveries even after a crash between commit and ack.
func (s Store) Settle(ctx context.Context, t Terminal) (string, error) {
	if t.Generation < 0 || t.Generation == 0 && (t.Status != "CANCELLED" || t.Started) {
		return "", errors.New("invalid terminal generation")
	}
	tx, e := s.DB.BeginTx(ctx, nil)
	if e != nil {
		return "", e
	}
	defer tx.Rollback()
	if e = lockQuota(ctx, tx, t.Owner); e != nil {
		return "", e
	}
	var state string
	var gen sql.NullInt64
	var old sql.NullString
	e = tx.QueryRowContext(ctx, `SELECT state,settled_generation,decision FROM mcp.usage_ledger
 WHERE command_id=$1 AND owner_id=$2 AND job_id=$3 AND settlement_version=2 FOR UPDATE`, t.Command, t.Owner, t.Job).Scan(&state, &gen, &old)
	if e != nil {
		return "", e
	}
	decision := t.decision()
	if gen.Valid {
		if gen.Int64 != t.Generation || old.String != decision && !(old.String == "refunded" && decision == "released") {
			return "", errors.New("conflicting terminal receipt")
		}
		return old.String, nil
	}
	if decision == "pending" {
		_, e = tx.ExecContext(ctx, "UPDATE mcp.usage_ledger SET decision='pending',settlement_revision=settlement_revision+1 WHERE command_id=$1 AND decision IS NULL", t.Command)
		if e != nil {
			return "", e
		}
		return decision, tx.Commit()
	}
	outcome := decision
	delta := 0
	if decision == "consumed" && state == "held" {
		delta = 1
	}
	if decision == "released" && state == "consumed" {
		delta = -1
		outcome = "refunded"
	}
	_, e = tx.ExecContext(ctx, `UPDATE mcp.usage_ledger SET state=$2,decision=$3,settlement_revision=settlement_revision+1,settled_generation=$4,settled_at=clock_timestamp()
 WHERE command_id=$1`, t.Command, decision, outcome, t.Generation)
	if e != nil {
		return "", e
	}
	_, e = tx.ExecContext(ctx, `INSERT INTO mcp.audit_events(request_id,owner_id,client_id,resource,action,outcome,usage_delta,operation_id)
 SELECT gen_random_uuid(),o.owner_id,o.client_id,g.resource,o.action,$2,$3,o.operation_id FROM mcp.operations o JOIN mcp.grants g ON g.id=o.grant_id WHERE o.command_id=$1`, t.Command, outcome, delta)
	if e != nil {
		return "", e
	}
	return outcome, tx.Commit()
}

// ClaimSettlement leases a single poll. A crash leaves it eligible again.
func (s Store) ClaimSettlement(ctx context.Context) (Terminal, error) {
	var t Terminal
	e := s.DB.QueryRowContext(ctx, `WITH pick AS (
 SELECT command_id FROM mcp.usage_ledger WHERE NOT acknowledged AND settlement_version=2 AND job_id IS NOT NULL AND next_check<=now()
 ORDER BY next_check LIMIT 1 FOR UPDATE SKIP LOCKED)
 UPDATE mcp.usage_ledger l SET next_check=now()+interval '10 seconds' FROM pick WHERE l.command_id=pick.command_id
 RETURNING l.command_id,l.owner_id,l.job_id`).Scan(&t.Command, &t.Owner, &t.Job)
	return t, e
}
func (s Store) Usage(ctx context.Context, owner, job int64) (string, error) {
	var status string
	e := s.DB.QueryRowContext(ctx, `SELECT coalesce(l.decision,l.state) FROM mcp.operations o JOIN mcp.usage_ledger l USING(command_id)
 WHERE o.owner_id=$1 AND o.job_id=$2 AND o.action='backtest_run' AND o.state='succeeded'`, owner, job).Scan(&status)
	return status, e
}
