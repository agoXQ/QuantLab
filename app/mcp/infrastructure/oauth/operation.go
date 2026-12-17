package oauth

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
)

var Conflict = errors.New("operation content conflict")
var Changed = errors.New("intent changed")

type Operation struct {
	FormPending, Created                       bool
	Command, ID, Client, State, Digest, Reason string
	Action, JobStatus                          string
	Job                                        int64
	Owner, Strategy, Version                   int64
	Expires                                    time.Time
	Payload                                    []byte
	Attempt                                    int
}

const opColumns = `o.command_id,o.operation_id,o.owner_id,o.client_id,o.state,o.digest,o.reason,o.expires_at,
 COALESCE(o.strategy_id,0),COALESCE(o.version_id,0),o.attempt,o.action,COALESCE(o.job_id,0),o.job_status,o.form_pending`

func (o *Operation) fields() []any {
	return []any{&o.Command, &o.ID, &o.Owner, &o.Client, &o.State, &o.Digest, &o.Reason, &o.Expires, &o.Strategy, &o.Version, &o.Attempt, &o.Action, &o.Job, &o.JobStatus, &o.FormPending}
}
func (s Store) crypt() (cipher.AEAD, error) {
	if len(s.Secret) < 32 {
		return nil, invalid
	}
	k := hmac.New(sha256.New, s.Secret)
	k.Write([]byte("quantlab/intent/v1"))
	block, e := aes.NewCipher(k.Sum(nil))
	if e != nil {
		return nil, e
	}
	return cipher.NewGCMWithRandomNonce(block)
}
func (s Store) open(o Operation, data []byte) (Operation, error) {
	if len(data) == 0 {
		return o, nil
	}
	a, e := s.crypt()
	if e != nil {
		return Operation{}, e
	}
	o.Payload, e = a.Open(nil, nil, data, []byte(o.Command))
	return o, e
}
func (s Store) Lookup(ctx context.Context, p Principal, id string, hash []byte) (Operation, error) {
	var o Operation
	var saved []byte
	err := s.DB.QueryRowContext(ctx, `SELECT `+opColumns+`,o.fingerprint FROM mcp.operations o JOIN mcp.grants g
 ON g.owner_id=o.owner_id AND g.client_id=o.client_id WHERE g.id=$1 AND o.operation_id=$2
 AND g.resource=$3 AND o.owner_id=$4 AND o.client_id=$5 AND g.revoked_at IS NULL AND g.expires_at>now()
 AND ((o.action='strategy_save' AND g.scopes @> ARRAY['research:guide','strategy:write']) OR (o.action IN ('backtest_run','backtest_cancel') AND 'backtest:run'=ANY(g.scopes))) AND (NOT o.needs_read OR 'strategy:read'=ANY(g.scopes))
 AND (o.state<>'awaiting_confirmation' OR g.id=o.grant_id)`, p.Grant, id, s.Resource, p.Owner, p.Client).Scan(append(o.fields(), &saved)...)
	if err != nil {
		return Operation{}, err
	}
	if hash != nil && subtle.ConstantTimeCompare(saved, hash) != 1 {
		return Operation{}, Conflict
	}
	if o.State == "awaiting_confirmation" && !time.Now().Before(o.Expires) {
		o.State = "rejected"
		o.Reason = "EXPIRED"
	}
	return o, nil
}
func (s Store) RequestSave(ctx context.Context, p Principal, id, summary string, hash, body []byte, read bool) (Operation, error) {
	return s.CreateIntent(ctx, p, id, summary, hash, body, read, false)
}

// CreateIntent chooses the channel once, before any prompt can be delivered.
func (s Store) CreateIntent(ctx context.Context, p Principal, id, summary string, hash, body []byte, read, form bool) (Operation, error) {
	tx, e := s.DB.BeginTx(ctx, nil)
	if e != nil {
		return Operation{}, e
	}
	defer tx.Rollback()
	var ok bool
	e = tx.QueryRowContext(ctx, `SELECT (NOT $6::boolean OR confirmation_version=1) AND scopes @> ARRAY['research:guide','strategy:write'] AND (NOT $5::boolean OR 'strategy:read'=ANY(scopes))
 FROM mcp.grants WHERE id=$1 AND resource=$2 AND owner_id=$3 AND client_id=$4
 AND revoked_at IS NULL AND expires_at>now() FOR UPDATE`, p.Grant, s.Resource, p.Owner, p.Client, read, form).Scan(&ok)
	if e != nil {
		return Operation{}, e
	}
	if !ok {
		return Operation{}, sql.ErrNoRows
	}
	key := uuid.NewString()
	a, e := s.crypt()
	if e != nil {
		return Operation{}, e
	}
	encrypted := a.Seal(nil, nil, body, []byte(key))
	_, e = tx.ExecContext(ctx, `INSERT INTO mcp.operations(command_id,operation_id,owner_id,client_id,grant_id,action,fingerprint,digest,needs_read,payload,expires_at,state,form_pending)
 VALUES($1,$2,$3,$4,$5,'strategy_save',$6,$7,$8,$9,now()+CASE WHEN $10 THEN interval '2 minutes' ELSE interval '10 minutes' END,'awaiting_confirmation',$10)
 ON CONFLICT(owner_id,client_id,operation_id) DO NOTHING`, key, id, p.Owner, p.Client, p.Grant, hash, summary, read, encrypted, form)
	if e != nil {
		return Operation{}, e
	}
	if e = tx.Commit(); e != nil {
		return Operation{}, e
	}
	o, err := s.Lookup(ctx, p, id, hash)
	o.Created = o.Command == key
	return o, err
}

// Intent only returns the body to the account holding the original grant.
// Lock grant before command, matching the revocation trigger's lock order.
func (s Store) Intent(ctx context.Context, owner int64, key string, decision *bool, summary string) (Operation, error) {
	return s.decide(ctx, owner, key, decision, summary, nil, "")
}

// ResolveForm accepts decisions only from the original authenticated grant.
// UNSUPPORTED is the sole transition back to a browser confirmation.
func (s Store) ResolveForm(ctx context.Context, p Principal, key, summary, outcome string) (Operation, error) {
	yes := outcome == "APPROVE"
	return s.decide(ctx, p.Owner, key, &yes, summary, &p, outcome)
}
func (s Store) decide(ctx context.Context, owner int64, key string, decision *bool, summary string, form *Principal, outcome string) (Operation, error) {
	tx, e := s.DB.BeginTx(ctx, nil)
	if e != nil {
		return Operation{}, e
	}
	defer tx.Rollback()
	var o Operation
	var data []byte
	var expired bool
	var grant, client string
	var version int32
	e = tx.QueryRowContext(ctx, `SELECT g.id,g.client_id,g.confirmation_version FROM mcp.grants g JOIN mcp.operations o ON o.grant_id=g.id
 WHERE o.command_id=$1 AND o.owner_id=$2 AND g.owner_id=$2 AND g.resource=$3 AND g.client_id=o.client_id
 AND g.revoked_at IS NULL AND g.expires_at>now() AND g.scopes @> ARRAY['research:guide','strategy:write']
 AND (NOT o.needs_read OR 'strategy:read'=ANY(g.scopes)) FOR UPDATE OF g`, key, owner, s.Resource).Scan(&grant, &client, &version)
	if e != nil {
		return Operation{}, e
	}
	e = tx.QueryRowContext(ctx, `SELECT `+opColumns+`,o.payload,o.expires_at<=clock_timestamp() FROM mcp.operations o WHERE command_id=$1 FOR UPDATE`, key).Scan(append(o.fields(), &data, &expired)...)
	if e != nil {
		return Operation{}, e
	}
	if o.FormPending != (form != nil) || form != nil && (version != 1 || grant != form.Grant || client != form.Client) {
		return Operation{}, sql.ErrNoRows
	}
	if decision == nil && expired && o.State == "awaiting_confirmation" {
		o.State = "rejected"
		o.Reason = "EXPIRED"
		return o, nil
	}
	if decision != nil && o.Digest != summary {
		return Operation{}, Changed
	}
	if o.State == "awaiting_confirmation" && (expired || decision != nil) {
		o.State = "rejected"
		o.Reason = "DECLINED"
		if expired {
			o.Reason = "EXPIRED"
		} else if outcome == "UNSUPPORTED" {
			// Preserve the original operation, grant, digest and remaining lifetime.
			if _, e = tx.ExecContext(ctx, "UPDATE mcp.operations SET form_pending=false WHERE command_id=$1", key); e != nil {
				return Operation{}, e
			}
			o.FormPending = false
			o.State = "awaiting_confirmation"
			o.Reason = ""
			return o, tx.Commit()
		} else if outcome == "CANCELLED" || outcome == "EXPIRED" || outcome == "INVALID_RESPONSE" {
			o.Reason = outcome
		} else if *decision {
			o.State = "accepted"
			o.Reason = ""
		}
		_, e = tx.ExecContext(ctx, `UPDATE mcp.operations SET state=$2,reason=$3,
 payload=CASE WHEN $2='accepted' THEN payload END,due=CASE WHEN $2='accepted' THEN now() END WHERE command_id=$1`, key, o.State, o.Reason)
		if e != nil {
			return Operation{}, e
		}
	}
	if e = tx.Commit(); e != nil {
		return Operation{}, e
	}
	if o.State == "awaiting_confirmation" {
		return s.open(o, data)
	}
	return o, nil
}

func (s Store) Claim(ctx context.Context) (Operation, error) { return s.claim(ctx, false) }
func (s Store) claim(ctx context.Context, compute bool) (Operation, error) {
	var o Operation
	var data []byte
	e := s.DB.QueryRowContext(ctx, `UPDATE mcp.operations o SET attempt=attempt+1,state='dispatching',due=now()+CASE WHEN action='backtest_run' THEN interval '195 seconds' ELSE interval '30 seconds' END
 WHERE command_id=(SELECT command_id FROM mcp.operations WHERE ((NOT $1 AND action='strategy_save') OR ($1 AND action IN ('backtest_run','backtest_cancel'))) AND due<=now()
 ORDER BY due LIMIT 1 FOR UPDATE SKIP LOCKED)
 RETURNING `+opColumns+`,payload`, compute).Scan(append(o.fields(), &data)...)
	if e != nil {
		return Operation{}, e
	}
	opened, err := s.open(o, data)
	if err != nil {
		if resolveErr := s.Resolve(ctx, o, 0, 0, "UNKNOWN"); resolveErr != nil {
			return Operation{}, resolveErr
		}
	}
	return opened, err
}
func (s Store) Resolve(ctx context.Context, o Operation, st, ver int64, reason string) error {
	state := "succeeded"
	var delay any
	if reason == "UNKNOWN" {
		state = "reconciling"
		if o.Attempt < 10 {
			delay = min(60, 1<<min(o.Attempt-1, 6))
		} else {
			reason = "MANUAL_REVIEW"
		}
	} else if reason != "" {
		state = "rejected"
	} else if o.Action == "strategy_save" && (st < 1 || ver < 1) || o.Action != "strategy_save" && o.Job < 1 {
		return fmt.Errorf("missing version receipt")
	}
	_, e := s.DB.ExecContext(ctx, `UPDATE mcp.operations SET job_id=NULLIF($8::bigint,0),job_status=$9,state=$3,strategy_id=NULLIF($4::bigint,0),version_id=NULLIF($5::bigint,0),reason=$6,
 due=now()+$7::integer*interval '1 second',payload=CASE WHEN $3='reconciling' THEN payload END
 WHERE command_id=$1 AND attempt=$2 AND state='dispatching'`, o.Command, o.Attempt, state, st, ver, reason, delay, o.Job, o.JobStatus)
	return e
}
func (s Store) Expire(ctx context.Context) error {
	_, e := s.DB.ExecContext(ctx, `UPDATE mcp.operations SET state='rejected',reason='EXPIRED',payload=NULL
 WHERE state='awaiting_confirmation' AND expires_at<=now()`)
	return e
}
