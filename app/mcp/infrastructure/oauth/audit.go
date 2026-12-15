package oauth

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/agoXQ/QuantLab/app/mcp/domain/page"
	"github.com/google/uuid"
)

type Event struct {
	Seq                              int64
	Request, Client, Action, Outcome string
	At                               time.Time
	Delta                            int32
}

// Start reserves a per-account call slot. Store no argument, prompt or credential.
func (s Store) Start(ctx context.Context, p Principal, id, action string, limit int) (bool, error) {
	tx, e := s.DB.BeginTx(ctx, nil)
	if e != nil {
		return false, e
	}
	defer tx.Rollback()
	if _, e = tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock($1::bigint)", p.Owner); e != nil {
		return false, e
	}
	var count int
	e = tx.QueryRowContext(ctx, `SELECT count(*) FROM mcp.audit_events WHERE owner_id=$1 AND resource=$2
 AND occurred_at>clock_timestamp()-interval '1 minute' AND outcome<>'RATE_LIMITED' AND action NOT LIKE 'grant.%'`, p.Owner, s.Resource).Scan(&count)
	if e != nil {
		return false, e
	}
	status := "pending"
	if count >= limit {
		status = "RATE_LIMITED"
	}
	_, e = tx.ExecContext(ctx, `INSERT INTO mcp.audit_events(request_id,owner_id,client_id,resource,action,outcome)
 VALUES($1,$2,$3,$4,$5,$6)`, id, p.Owner, p.Client, s.Resource, action, status)
	if e != nil {
		return false, e
	}
	return count < limit, tx.Commit()
}
func (s Store) Finish(ctx context.Context, id, outcome string) error {
	_, e := s.DB.ExecContext(ctx, "UPDATE mcp.audit_events SET outcome=$2 WHERE request_id=$1 AND outcome='pending'", id, outcome)
	return e
}
func (s Store) History(ctx context.Context, owner int64, filter, cursor string, limit int) ([]Event, string, error) {
	if limit < 1 || limit > 100 || len(filter) > 64 {
		return nil, "", page.Invalid
	}
	binding := fmt.Sprintf("audit:%d:%q:%q", owner, s.Resource, filter)
	before, e := page.Parse(s.Secret, binding, cursor)
	if e != nil {
		return nil, "", e
	}
	var identifier *uuid.UUID
	if id, err := uuid.Parse(filter); err == nil && strings.EqualFold(id.String(), filter) {
		identifier = &id
	}
	rows, e := s.DB.QueryContext(ctx, `SELECT seq,request_id,client_id,action,outcome,occurred_at,usage_delta
 FROM mcp.audit_events WHERE owner_id=$1 AND resource=$2 AND ($3='' OR request_id=$6::uuid OR operation_id=$6::uuid OR action=$3)
 AND ($4::bigint=0 OR seq<$4) ORDER BY seq DESC LIMIT $5`, owner, s.Resource, filter, before, limit+1, identifier)
	if e != nil {
		return nil, "", e
	}
	defer rows.Close()
	out := []Event{}
	for rows.Next() {
		var v Event
		if e = rows.Scan(&v.Seq, &v.Request, &v.Client, &v.Action, &v.Outcome, &v.At, &v.Delta); e != nil {
			return nil, "", e
		}
		if len(out) == limit {
			return out, page.Sign(s.Secret, binding, out[limit-1].Seq), nil
		}
		out = append(out, v)
	}
	return out, "", rows.Err()
}
