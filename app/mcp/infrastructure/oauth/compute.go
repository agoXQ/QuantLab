package oauth

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"github.com/google/uuid"
	"time"
)

var Budget = errors.New("compute budget exhausted")
var Stale = errors.New("preview unavailable")

type Compute struct {
	Preview  string
	Digest   string
	Job      int64
	Grant    string
	Accepted int64
}

const balance = `SELECT greatest(0,least(
 COALESCE(c.daily_limit,20)-(SELECT count(*) FROM mcp.usage_ledger WHERE owner_id=g.owner_id AND period=($3::timestamptz AT TIME ZONE 'Asia/Shanghai')::date AND state!='released'),
 a.task_limit-(SELECT count(*) FROM mcp.usage_ledger WHERE grant_id=a.grant_id AND state!='released')))
 FROM mcp.authorization_limits a JOIN mcp.grants g ON g.id=a.grant_id
 LEFT JOIN mcp.compute_limits c ON c.owner_id=g.owner_id
 WHERE a.grant_id=$2 AND (c.owner_id IS NULL OR c.expires_at>$3) AND g.owner_id=$1 AND g.revoked_at IS NULL AND g.expires_at>$3`

func (s Store) Balance(ctx context.Context, p Principal) (int, error) {
	var n int
	e := s.DB.QueryRowContext(ctx, balance, p.Owner, p.Grant, time.Now()).Scan(&n)
	return n, e
}
func (s Store) Remember(ctx context.Context, p Principal, id, digest string, expires int64) error {
	_, e := s.DB.ExecContext(ctx, "INSERT INTO mcp.run_preview(id,grant_id,digest,expires_at) VALUES($1,$2,$3,$4)", id, p.Grant, digest, time.UnixMilli(expires))
	return e
}

// Lock order is operation key, account, grant, authorization limit, preview.
// Reservations count against their original local date until settled.
func (s Store) Accept(ctx context.Context, p Principal, id string, hash []byte, c Compute) (Operation, error) {
	tx, e := s.DB.BeginTx(ctx, nil)
	if e != nil {
		return Operation{}, e
	}
	defer tx.Rollback()
	if _, e = tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock(hashtextextended(lower($1),0))", id); e != nil {
		return Operation{}, e
	}
	var exists bool
	if e = tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT FROM mcp.operations WHERE owner_id=$1 AND client_id=$2 AND operation_id=$3)", p.Owner, p.Client, id).Scan(&exists); e != nil {
		return Operation{}, e
	}
	if exists {
		tx.Rollback()
		return s.Lookup(ctx, p, id, hash)
	}
	run := c.Job == 0
	action := "backtest_cancel"
	if run {
		action = "backtest_run"
		// A default account has no row to lock. Use the two-int lock space
		// (separate from operation keys) across every grant for the owner.
		if _, e = tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock(1296257056, hashint8($1::bigint))", p.Owner); e != nil {
			return Operation{}, e
		}
		if _, e = tx.ExecContext(ctx, "SELECT owner_id FROM mcp.compute_limits WHERE owner_id=$1 FOR UPDATE", p.Owner); e != nil {
			return Operation{}, e
		}
	}
	var expires time.Time
	e = tx.QueryRowContext(ctx, `SELECT expires_at FROM mcp.grants WHERE id=$1 AND owner_id=$2 AND client_id=$3 AND resource=$4 AND revoked_at IS NULL AND 'backtest:run'=ANY(scopes) AND (NOT $5 OR 'strategy:read'=ANY(scopes)) FOR UPDATE`, p.Grant, p.Owner, p.Client, s.Resource, run).Scan(&expires)
	if e != nil {
		return Operation{}, e
	}
	if run {
		if e = tx.QueryRowContext(ctx, "SELECT task_limit FROM mcp.authorization_limits WHERE grant_id=$1 FOR UPDATE", p.Grant).Scan(new(int)); e != nil {
			return Operation{}, e
		}
	}
	var at time.Time
	if e = tx.QueryRowContext(ctx, "SELECT clock_timestamp()").Scan(&at); e != nil {
		return Operation{}, e
	}
	if !at.Before(expires) {
		return Operation{}, sql.ErrNoRows
	}
	key := uuid.NewString()
	if run {
		var n int
		e = tx.QueryRowContext(ctx, balance, p.Owner, p.Grant, at).Scan(&n)
		if e == sql.ErrNoRows || e == nil && n < 1 {
			return Operation{}, Budget
		}
		if e != nil {
			return Operation{}, e
		}
		e = tx.QueryRowContext(ctx, `UPDATE mcp.run_preview SET command_id=$1 WHERE id=$2 AND grant_id=$3 AND digest=$4 AND expires_at>$5 AND command_id IS NULL RETURNING id`, key, c.Preview, p.Grant, c.Digest, at).Scan(new(string))
		if e == sql.ErrNoRows {
			return Operation{}, Stale
		}
		if e != nil {
			return Operation{}, e
		}
	}
	c.Grant = p.Grant
	c.Accepted = at.UnixMilli()
	b, e := json.Marshal(c)
	if e != nil {
		return Operation{}, e
	}
	a, e := s.crypt()
	if e != nil {
		return Operation{}, e
	}
	_, e = tx.ExecContext(ctx, `INSERT INTO mcp.operations(command_id,operation_id,owner_id,client_id,grant_id,action,fingerprint,digest,needs_read,payload,expires_at,state,due,accepted_at)
 VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,'accepted',now(),$12)`, key, id, p.Owner, p.Client, p.Grant, action, hash, c.Digest, run, a.Seal(nil, nil, b, []byte(key)), expires, at)
	if e != nil {
		return Operation{}, e
	}
	if run {
		_, e = tx.ExecContext(ctx, `INSERT INTO mcp.usage_ledger(command_id,owner_id,grant_id,period,state) VALUES($1,$2,$3,($4::timestamptz AT TIME ZONE 'Asia/Shanghai')::date,'held')`, key, p.Owner, p.Grant, at)
		if e != nil {
			return Operation{}, e
		}
	}
	if e = tx.Commit(); e != nil {
		return Operation{}, e
	}
	return s.Lookup(ctx, p, id, hash)
}
func (s Store) ClaimCompute(ctx context.Context) (Operation, error) { return s.claim(ctx, true) }
func (s Store) Overdue(ctx context.Context) (int, error) {
	var count int
	e := s.DB.QueryRowContext(ctx, "SELECT count(*) FROM mcp.usage_ledger WHERE state='held' AND created_at<now()-interval '5 minutes'").Scan(&count)
	return count, e
}

// ReadJobID lets a reauthorized read-only client filter its own jobs without
// exposing command receipts or requiring permission to start a new run.
func (s Store) ReadJobID(ctx context.Context, p Principal, id string) (int64, error) {
	var job int64
	err := s.DB.QueryRowContext(ctx, `SELECT o.job_id FROM mcp.operations o JOIN mcp.grants g ON g.owner_id=o.owner_id AND g.client_id=o.client_id
 WHERE g.id=$1 AND g.resource=$2 AND o.owner_id=$3 AND o.client_id=$4 AND o.operation_id=$5
 AND g.revoked_at IS NULL AND g.expires_at>now() AND 'backtest:read'=ANY(g.scopes)
 AND o.action IN ('backtest_run','backtest_cancel') AND o.state='succeeded'`, p.Grant, s.Resource, p.Owner, p.Client, id).Scan(&job)
	return job, err
}
