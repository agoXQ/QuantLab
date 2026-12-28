package console

import (
	"context"
	"crypto/hmac"
	"database/sql"
	"errors"
	"github.com/lib/pq"
	"time"
)

// Unaccepted previews are valid only in the current executor lifetime.
// An audit outage cannot reliably invalidate anything in the control DB.
// Dropping this actor's nonce makes outstanding proofs unusable immediately,
// including after restart. Accepted intents still resolve by receipt alone.
func (s *Service) proof(actor, code string) string {
	epoch, ok := s.proofEpoch.Load(actor)
	if !ok {
		epoch, _ = s.proofEpoch.LoadOrStore(actor, secret())
	}
	return s.digest("proof", actor, epoch, code)
}

type intent struct {
	event
	Session, Req, Snap, Proof string
	Generation, OID           int64
	Expected                  int
	Expires                   time.Time
}

func load(ctx context.Context, tx *sql.Tx, id string) (intent, error) {
	var i intent
	err := tx.QueryRowContext(ctx, `SELECT id::text,actor,session_hash,policy,target,generation,schema_name,table_name,relation_oid,action,expected,
 request_hash,snapshot_hash,confirmation_hash,state,expires_at,grants FROM ql_console.intent WHERE id=$1 FOR UPDATE`, id).
		Scan(&i.ID, &i.Actor, &i.Session, &i.Policy, &i.Target, &i.Generation, &i.Schema, &i.Table, &i.OID, &i.Action, &i.Expected, &i.Req, &i.Snap, &i.Proof, &i.State, &i.Expires, pq.Array(&i.Grants))
	if err == sql.ErrNoRows {
		return i, deny
	}
	if err != nil {
		return i, auditDown
	}
	return i, nil
}
func (i *intent) transition(ctx context.Context, tx *sql.Tx, next string) error {
	if next == "EXECUTING" {
		_, err := tx.ExecContext(ctx, `UPDATE ql_console.intent SET state='EXECUTING',accepted_at=clock_timestamp(),next_check=clock_timestamp()+interval '10 seconds',confirmation_hash='',request_hash='' WHERE id=$1`, i.ID)
		if err != nil {
			var pg *pq.Error
			if errors.As(err, &pg) && pg.Code == "23505" {
				return busyErr
			}
			return auditDown
		}
	} else {
		_, err := tx.ExecContext(ctx, `UPDATE ql_console.intent SET state=$2,confirmation_hash='',request_hash='',snapshot_hash='' WHERE id=$1`, i.ID, next)
		if err != nil {
			return auditDown
		}
	}
	i.State = next
	if next == "COMMITTED" {
		i.Count = &i.Expected
	}
	if next == "NOT_COMMITTED" {
		n := 0
		i.Count = &n
	}
	return logEvent(ctx, tx, i.event)
}
func (s *Service) authorizeIntent(ctx context.Context, q request) (*intent, error) {
	tx, err := s.ctl.BeginTx(ctx, nil)
	if err != nil {
		return nil, auditDown
	}
	defer tx.Rollback()
	if err = s.session(ctx, tx, q, true); err != nil {
		return nil, err
	}
	i, err := load(ctx, tx, q.ID)
	if err != nil {
		return nil, err
	}
	t := s.targets[i.Target]
	if i.Actor != q.Actor || t == nil || !t.allowed(q.Actor) || i.Policy != s.scope(q.Actor, t) || i.Generation != t.Generation {
		return nil, deny
	}
	if q.Path != "status" && q.Session != i.Session {
		return nil, deny
	}
	if q.Path == "confirm" && (q.TargetID != i.Target || !t.writable(q.Actor)) {
		return nil, deny
	}
	i.RID = q.RequestID
	if i.State != "PREVIEWED" {
		if q.Path == "confirm" && i.State != "COMMITTED" && i.State != "EXECUTING" && i.State != "UNKNOWN" && i.State != "NOT_COMMITTED" {
			return nil, stale
		}
		return nil, nil
	}
	next := "CANCELLED"
	if !s.now().Before(i.Expires) {
		next = "EXPIRED"
	} else if q.Path == "confirm" {
		proof := s.proof(q.Actor, q.Confirmation)
		req := s.digest("request", i.ID, q.Session, q.Actor, t.ID, q.SQL)
		if !hmac.Equal([]byte(i.Proof), []byte(proof)) || !hmac.Equal([]byte(i.Req), []byte(req)) {
			next = "REJECTED"
		} else {
			next = "EXECUTING"
		}
	}
	if err = i.transition(ctx, tx, next); err != nil {
		return nil, err
	}
	if tx.Commit() != nil {
		return nil, auditDown
	}
	if next == "EXECUTING" {
		return &i, nil
	}
	if q.Path == "confirm" {
		if next == "EXPIRED" {
			return nil, errors.New("EXPIRED")
		}
		return nil, stale
	}
	return nil, nil
}
func (s *Service) changeStatus(ctx context.Context, q request) (object, error) {
	if _, err := s.authorizeIntent(ctx, q); err != nil {
		return nil, err
	}
	return s.history(ctx, q)
}
func (s *Service) confirm(ctx context.Context, q request, t *target) (object, error) {
	i, err := s.authorizeIntent(ctx, q)
	if err != nil {
		return nil, err
	}
	if i == nil {
		return s.history(ctx, q)
	}
	return s.applyIntent(ctx, q, t, *i)
}
