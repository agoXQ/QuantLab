package console

import (
	"context"
	"crypto/hmac"
	"database/sql"
	"github.com/agoXQ/QuantLab/app/sqlconsole/internal/engine"
	"github.com/lib/pq"
	"strconv"
	"strings"
	"time"
)

type execer interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
}
type rowScanner interface{ Scan(...any) error }
type event struct {
	Grants                                                       []string
	ID, Actor, Target, Policy, Schema, Table, Action, State, RID string
	Count                                                        *int
	Elapsed                                                      int64
}

func (s *Service) policy() string { return s.digest("workspace", s.cfg.Revision, s.cfg.Targets) }
func (s *Service) scope(actor string, t *target) string {
	if t == nil {
		return ""
	}
	if t.DirectSQL {
		// Omitted and empty rule lists are equivalent. Live grants are still
		// checked for each operation before returning it to the actor.
		return s.digest("direct-visibility", actor, t.ID, t.Database, t.Generation, slicesAdmin(t, actor))
	}
	return s.digest("visibility", actor, t.ID, t.Database, t.Generation, t.Tables, slicesAdmin(t, actor))
}
func slicesAdmin(t *target, a string) bool {
	for _, x := range t.Admins {
		if x == a {
			return true
		}
	}
	return false
}
func (s *Service) event(q request, t *target, action, state string) event {
	return event{ID: newID(), Actor: q.Actor, Target: q.TargetID, Policy: s.scope(q.Actor, t), Action: action, State: state, RID: q.RequestID}
}
func logEvent(ctx context.Context, db execer, e event) error {
	_, err := db.ExecContext(ctx, `INSERT INTO ql_console.event
 (id,actor,target,policy,schema_name,table_name,action,state,request_id,affected,elapsed_ms,grants)
 VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,COALESCE($12::text[],'{}'))`, e.ID, e.Actor, e.Target, e.Policy, e.Schema, e.Table, e.Action, e.State, e.RID, e.Count, e.Elapsed, pq.Array(e.Grants))
	if err != nil {
		return auditDown
	}
	return nil
}
func (s *Service) open(ctx context.Context, q request) (object, error) {
	targets := []object{}
	role := "reader"
	for _, item := range s.cfg.Targets {
		t := s.targets[item.ID]
		if !t.allowed(q.Actor) {
			continue
		}
		targets = append(targets, t.public(q.Actor))
		if slicesAdmin(t, q.Actor) {
			role = "admin"
		}
	}
	session := secret()
	until := s.now().UTC().Add(15 * time.Minute)
	if q.Expires.Before(until) {
		until = q.Expires.UTC()
	}
	res, err := s.ctl.ExecContext(ctx, `INSERT INTO ql_console.workspace(session_hash,actor,token_hash,policy,expires_at) SELECT $1,$2,$3,$4,$5 WHERE $4::text=(SELECT policy FROM ql_console.policy_epoch ORDER BY revision DESC LIMIT 1)`, s.digest(session), q.Actor, s.digest(q.Token), s.policy(), until)
	if err != nil {
		return nil, auditDown
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return nil, deny
	}
	return object{"role": role, "targets": targets, "session": session, "expiresAt": until}, nil
}
func (s *Service) session(ctx context.Context, db interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}, q request, lock bool) error {
	stmt := `SELECT 1 FROM ql_console.workspace WHERE session_hash=$1 AND actor=$2 AND token_hash=$3 AND policy=$4 AND policy=(SELECT policy FROM ql_console.policy_epoch ORDER BY revision DESC LIMIT 1) AND expires_at>$5 AND revoked_at IS NULL`
	if lock {
		stmt += " FOR UPDATE"
	}
	var i int
	err := db.QueryRowContext(ctx, stmt, q.Session, q.Actor, s.digest(q.Token), s.policy(), s.now()).Scan(&i)
	if err == sql.ErrNoRows {
		return deny
	}
	if err != nil {
		return auditDown
	}
	return nil
}
func (s *Service) revoke(ctx context.Context, q request) (object, error) {
	tx, err := s.ctl.BeginTx(ctx, nil)
	if err != nil {
		return nil, auditDown
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `UPDATE ql_console.workspace SET revoked_at=clock_timestamp() WHERE session_hash=$1 AND actor=$2 AND token_hash=$3 AND revoked_at IS NULL`, q.Session, q.Actor, s.digest(q.Token))
	if err != nil {
		return nil, auditDown
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return object{"revoked": true}, nil
	}
	_, err = tx.ExecContext(ctx, `WITH expired AS (
 UPDATE ql_console.intent SET state='CANCELLED',confirmation_hash='',request_hash='',snapshot_hash=''
 WHERE session_hash=$1 AND actor=$2 AND state='PREVIEWED' RETURNING *)
 INSERT INTO ql_console.event(id,actor,target,policy,schema_name,table_name,action,state,request_id,grants)
 SELECT id,actor,target,policy,schema_name,table_name,action,state,$3,grants FROM expired`, q.Session, q.Actor, q.RequestID)
	if err != nil || tx.Commit() != nil {
		return nil, auditDown
	}
	return object{"revoked": true}, nil
}
func (s *Service) cursor(actor string, started time.Time, id string) string {
	value := strconv.FormatInt(started.UnixMicro(), 10) + "." + id
	return value + "." + s.digest("cursor", actor, value)
}
func (s *Service) history(ctx context.Context, q request) (object, error) {
	return s.visibleOperations(ctx, q, nil)
}

// The immediate write response already has a server-authorized, single-table
// intent. Resolve only that scope. History and arbitrary status requests must
// continue to check every grant, including join dependencies.
func (s *Service) visibleOperations(ctx context.Context, q request, applied *intent) (object, error) {
	if applied != nil && (q.Path != "confirm" || q.ID != applied.ID || q.Actor != applied.Actor || q.TargetID != applied.Target) {
		return nil, deny
	}
	before := time.Date(9999, 12, 31, 0, 0, 0, 0, time.UTC)
	lastID := "ffffffff-ffff-ffff-ffff-ffffffffffff"
	if q.Cursor != "" {
		parts := strings.Split(q.Cursor, ".")
		if len(parts) != 3 || !uuid.MatchString(parts[1]) {
			return nil, deny
		}
		n, e := strconv.ParseInt(parts[0], 10, 64)
		before = time.UnixMicro(n).UTC()
		lastID = parts[1]
		if e != nil || !hmac.Equal([]byte(q.Cursor), []byte(s.cursor(q.Actor, before, lastID))) {
			return nil, deny
		}
	}
	// A single operation belongs to one database. Resolve that database
	// from the audited event, then recheck *all* dependencies there. Neither
	// client input nor an unrelated offline target should decide visibility.
	var targetID string
	if applied != nil {
		targetID = applied.Target
	} else if q.Path != "history" {
		err := s.ctl.QueryRowContext(ctx, `SELECT target FROM ql_console.event
    WHERE id=$1 AND actor=$2 ORDER BY seq DESC LIMIT 1`, q.ID, q.Actor).Scan(&targetID)
		if err == sql.ErrNoRows {
			return nil, deny
		}
		if err != nil {
			return nil, auditDown
		}
		if s.targets[targetID] == nil {
			return nil, deny
		}
	}
	scopes := []string{}
	grants := []string{}
	for _, t := range s.targets {
		if t.allowed(q.Actor) && (targetID == "" || t.ID == targetID) {
			allowed, err := s.liveGrants(ctx, q.Actor, t, applied)
			if err != nil {
				return nil, databaseError(err)
			}
			grants = append(grants, allowed...)
			scopes = append(scopes, s.scope(q.Actor, t))
		}
	}
	id := q.ID
	if id == "" {
		id = "00000000-0000-0000-0000-000000000000"
	}
	rows, e := s.ctl.QueryContext(ctx, `SELECT id::text,target,schema_name,table_name,action,state,affected,started,created_at
 FROM (SELECT DISTINCT ON(id) seq,id,target,schema_name,table_name,action,state,affected,grants,
 min(created_at) OVER (PARTITION BY id) AS started,created_at
 FROM ql_console.event WHERE actor=$1 AND policy=ANY($2) AND ($3 OR id=$4)
 ORDER BY id,seq DESC) latest WHERE grants <@ $7::text[] AND (started,id)<($5::timestamptz,$8::uuid) ORDER BY started DESC,latest.id DESC LIMIT $6`,
		q.Actor, pq.Array(scopes), q.Path == "history", id, before, q.Limit+1, pq.Array(grants), lastID)
	if e != nil {
		return nil, auditDown
	}
	defer rows.Close()
	items := []object{}
	var cursor any
	var last time.Time
	for rows.Next() {
		if len(items) == q.Limit {
			cursor = s.cursor(q.Actor, last, lastID)
			break
		}
		var id, target, schema, table, op, state string
		var n sql.NullInt64
		var started, updated time.Time
		if e = rows.Scan(&id, &target, &schema, &table, &op, &state, &n, &started, &updated); e != nil {
			return nil, auditDown
		}
		item := object{"operationId": id, "actorId": q.Actor, "targetId": target, "action": op, "state": state, "createdAt": started.UTC(), "updatedAt": updated.UTC()}
		if table != "" {
			item["schema"] = schema
			item["table"] = table
		}
		if n.Valid {
			item["affected"] = n.Int64
		}
		last = started
		lastID = id
		items = append(items, item)
	}
	if rows.Err() != nil {
		return nil, auditDown
	}
	if q.Path != "history" {
		if len(items) == 0 {
			return nil, deny
		}
		return items[0], nil
	}
	return object{"items": items, "nextCursor": cursor}, nil
}
func (s *Service) dispatch(ctx context.Context, q request, t *target) (out any, err error) {
	if q.Path == "catalog" || q.Path == "preview" || q.Path == "query" || q.Path == "confirm" {
		if _, loaded := s.active.LoadOrStore(q.Actor, true); loaded {
			return nil, capacity
		}
		defer s.active.Delete(q.Actor)
	}
	// Rotate before releasing the actor slot so an immediate retry cannot
	// reuse a proof whose admission may have lost its audit connection.
	if q.Path == "confirm" || q.Path == "preview" || q.Path == "cancel" || q.Path == "revoke" || q.Resolve {
		defer func() {
			if err == auditDown {
				s.proofEpoch.Delete(q.Actor)
			}
		}()
	}
	if q.Path == "open" {
		return s.open(ctx, q)
	}
	if q.Path == "revoke" {
		return s.revoke(ctx, q)
	}
	if err := s.session(ctx, s.ctl, q, false); err != nil {
		return nil, err
	}
	if q.Path == "history" || q.Path == "status" && !q.Resolve {
		return s.history(ctx, q)
	}
	if q.Path == "catalog" {
		tx, e := t.ro.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
		if e != nil {
			return nil, databaseError(e)
		}
		defer tx.Rollback()
		if e = configure(ctx, tx); e != nil {
			return nil, e
		}
		items, e := catalogFor(ctx, tx, t, t.writable(q.Actor))
		if e != nil {
			return nil, e
		}
		if err := tx.Commit(); err != nil {
			return nil, err
		}
		return object{"tables": items, "target": t.public(q.Actor)}, nil
	}
	return s.execute(ctx, q, t)
}

// Track each referenced table separately. Include its visible columns even
// when a column is used only in a join predicate, filter, or aggregate.
func (s *Service) grant(actor string, t *target, table engine.Table, op string) string {
	cols := []string{}
	visible := []string{}
	for _, c := range table.Columns {
		visible = append(visible, c.Name)
		if op == "INSERT" && !c.Insertable || op == "UPDATE" && !c.Updatable {
			continue
		}
		cols = append(cols, c.Name)
	}
	return s.digest("grant", actor, t.ID, t.Generation, table.Schema, table.Table, table.OID, op, cols, visible)
}
func (s *Service) liveGrants(ctx context.Context, actor string, t *target, applied *intent) ([]string, error) {
	tx, e := t.ro.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if e != nil {
		return nil, e
	}
	defer tx.Rollback()
	if e = configure(ctx, tx); e != nil {
		return nil, e
	}
	// An operational write freeze must not obscure existing receipts.
	if e = checkRole(ctx, tx, t.Database); e != nil {
		return nil, e
	}
	var schema, name string
	if applied != nil {
		schema, name = applied.Schema, applied.Table
	}
	tables, e := t.lookup(ctx, tx, slicesAdmin(t, actor))(schema, name)
	if e != nil {
		return nil, e
	}
	grants := []string{}
	for _, tab := range tables {
		for _, op := range tab.Actions {
			grants = append(grants, s.grant(actor, t, tab, op))
		}
	}
	return grants, tx.Commit()
}
