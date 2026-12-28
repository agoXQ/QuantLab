package console

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"github.com/agoXQ/QuantLab/app/sqlconsole/internal/engine"
	"github.com/lib/pq"
	"slices"
	"time"
)

func databaseError(err error) error {
	var pg *pq.Error
	if errors.As(err, &pg) {
		switch string(pg.Code) {
		case "55P03", "40P01", "40001":
			return busyErr
		case "57014":
			return errors.New("TIMEOUT")
		case "42501":
			return deny
		}
		switch string(pg.Code.Class()) {
		case "23":
			return errors.New("CONSTRAINT")
		case "22", "42":
			return errors.New("INVALID_SQL")
		}
		return targetDown
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return errors.New("TIMEOUT")
	}
	if err != nil && codes[err.Error()] == 0 {
		return targetDown
	}
	return err
}
func (s *Service) execute(ctx context.Context, q request, t *target) (any, error) {
	if q.Path == "cancel" || q.Path == "status" {
		return s.changeStatus(ctx, q)
	}
	if q.Path == "confirm" {
		return s.confirm(ctx, q, t)
	}
	if q.Path != "query" && q.Path != "preview" {
		return nil, deny
	}
	start := time.Now()
	e := s.event(q, t, "UNKNOWN", "EXECUTING")
	if err := logEvent(ctx, s.ctl, e); err != nil {
		return nil, err
	}
	result, err := s.read(ctx, q, t, &e)
	if err != nil {
		e.State = "FAILED"
		if errors.Is(err, deny) || err.Error() == "DENIED" {
			e.State = "DENIED"
		}
		e.Elapsed = time.Since(start).Milliseconds()
		auditCtx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		if logEvent(auditCtx, s.ctl, e) != nil {
			return nil, auditDown
		}
	}
	return result, databaseError(err)
}
func (s *Service) read(ctx context.Context, q request, t *target, e *event) (outcome any, resultErr error) {
	start := time.Now()
	tx, err := t.ro.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, err
	}
	if err = configure(ctx, tx); err != nil {
		_ = tx.Rollback()
		return nil, err
	}
	pid, err := checkDatabaseRole(ctx, tx, t.Database, "")
	if err != nil {
		_ = tx.Rollback()
		return nil, err
	}
	// Start the cleanup budget on cancellation. A fresh reader connection
	// can be dialing while the query socket and rollback unwind.
	settled := make(chan struct{})
	drained := make(chan error, 1)
	stop := context.AfterFunc(ctx, func() { drained <- t.waitForReader(pid, settled) })
	defer func() {
		_ = tx.Rollback()
		close(settled)
		if !stop() {
			if drainErr := <-drained; drainErr != nil {
				outcome, resultErr = nil, drainErr
			}
		}
	}()
	plan, err := engine.ParseWithLookup(q.SQL, t.lookup(ctx, tx, t.writable(q.Actor)))
	if err != nil {
		return nil, err
	}
	if (q.Path == "query") != (plan.Op == "SELECT") {
		return nil, unsafeWrite
	}
	if len(plan.Tables) == 0 {
		return nil, deny
	}
	e.Action = plan.Op
	for _, tab := range plan.Tables {
		e.Grants = append(e.Grants, s.grant(q.Actor, t, tab, plan.Op))
	}
	tab := plan.Tables[0]
	e.Table, e.Schema = tab.Table, tab.Schema
	// Resolve names first, then lock and recheck identities in a fresh snapshot.
	for _, tbl := range plan.Tables {
		if _, err = tx.ExecContext(ctx, "SELECT "+pq.QuoteIdentifier(tbl.Columns[0].Name)+" FROM ONLY "+qualified(tbl.Schema, tbl.Table)+" LIMIT 0"); err != nil {
			return nil, err
		}
		current, err := t.inspect(ctx, tx, tbl, false, t.writable(q.Actor))
		if err != nil || !sameTable(current, tbl) {
			return nil, stale
		}
	}
	if q.Path == "query" {
		result, err := plan.Query(ctx, tx)
		if err != nil {
			return nil, err
		}
		if err = tx.Commit(); err != nil {
			return nil, err
		}
		n := len(result.Rows)
		e.State = "SUCCEEDED"
		e.Count = &n
		e.Elapsed = time.Since(start).Milliseconds()
		out := object{"operationId": e.ID, "columns": result.Columns, "rows": result.Rows, "returned": n, "truncated": result.Truncated, "elapsedMs": e.Elapsed}
		if !fitsResponse(q.RequestID, out) {
			return nil, errors.New("TOO_LARGE")
		}
		if err = logEvent(ctx, s.ctl, *e); err != nil {
			return nil, err
		}
		return out, nil
	}
	changes, versions, err := plan.Preview(ctx, tx)
	if err != nil {
		return nil, err
	}
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	n := len(changes)
	e.Count = &n
	e.Elapsed = time.Since(start).Milliseconds()
	out := object{"operationId": e.ID, "changes": changes, "target": t.public(q.Actor), "action": plan.Op, "affected": n, "schema": tab.Schema, "table": tab.Table}
	if n == 0 {
		e.State = "NO_CHANGE"
		out["state"] = e.State
		out["changes"] = []engine.Change{}
		if err = logEvent(ctx, s.ctl, *e); err != nil {
			return nil, err
		}
		return out, nil
	}
	if n > 100 {
		return nil, errors.New("WRITE_LIMIT")
	}
	code := secret()
	e.State = "PREVIEWED"
	out["state"] = e.State
	out["confirmation"] = code
	until := s.now().UTC().Add(time.Minute)
	if q.Expires.Before(until) {
		until = q.Expires.UTC()
	}
	ctl, err := s.ctl.BeginTx(ctx, nil)
	if err != nil {
		return nil, auditDown
	}
	defer ctl.Rollback()
	if err = s.session(ctx, ctl, q, true); err != nil {
		return nil, err
	}
	var expiry time.Time
	if ctl.QueryRowContext(ctx, "SELECT expires_at FROM ql_console.workspace WHERE session_hash=$1", q.Session).Scan(&expiry) != nil {
		return nil, auditDown
	}
	if expiry.Before(until) {
		until = expiry.UTC()
	}
	out["expiresAt"] = until
	// Include the final expiry before persisting a confirmation.
	if !fitsResponse(q.RequestID, out) {
		return nil, errors.New("TOO_LARGE")
	}
	_, err = ctl.ExecContext(ctx, `INSERT INTO ql_console.intent
 (id,actor,session_hash,policy,target,generation,schema_name,table_name,relation_oid,action,expected,
 request_hash,snapshot_hash,confirmation_hash,state,expires_at,grants)
 VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,'PREVIEWED',$15,$16)`,
		e.ID, q.Actor, q.Session, e.Policy, t.ID, t.Generation, tab.Schema, tab.Table, tab.OID, plan.Op, n,
		s.digest("request", e.ID, q.Session, q.Actor, t.ID, q.SQL), s.snapshot(plan, changes, versions), s.proof(q.Actor, code), until, pq.Array(e.Grants))
	if err != nil || logEvent(ctx, ctl, *e) != nil || ctl.Commit() != nil {
		return nil, auditDown
	}
	return out, nil
}
func (s *Service) snapshot(p *engine.Plan, changes []engine.Change, versions []string) string {
	return s.digest("snapshot", p.Op, fmt.Sprintf("%#v", p.Tables), p.Bindings(), changes, versions)
}
func sameTable(a, b engine.Table) bool {
	return a.StructureVersion == b.StructureVersion && a.OID == b.OID && a.Schema == b.Schema && a.Table == b.Table && a.Partial == b.Partial && slices.Equal(a.Columns, b.Columns) && slices.Equal(a.PrimaryKey, b.PrimaryKey) && slices.Equal(a.Actions, b.Actions)
}
func (t *target) inspect(ctx context.Context, tx *sql.Tx, tab engine.Table, rw, admin bool) (engine.Table, error) {
	if t.DirectSQL {
		if tab.Schema == "" || tab.Table == "" {
			return engine.Table{}, deny
		}
		names, err := t.discover(ctx, tx, tab.Schema, tab.Table)
		if err != nil {
			return engine.Table{}, err
		}
		if len(names) != 1 {
			return engine.Table{}, deny
		}
		return t.metadata(ctx, tx, names[0], admin, rw)
	}
	for _, r := range t.Tables {
		if r.Schema == tab.Schema && r.Table == tab.Table {
			return t.metadata(ctx, tx, r, admin, rw)
		}
	}
	return engine.Table{}, deny
}

// Cancellation and connection close are asynchronous on the server. Keep the
// actor slot while checking only this reader's PID on the same target. Never
// retry the business SQL, acquire extra privileges, or exceed the pool quota.
const readerLocksSQL = `SELECT EXISTS (SELECT FROM pg_catalog.pg_locks
 WHERE pid=$1 AND pid<>pg_backend_pid() AND locktype='relation' AND granted)`

// Wait for a post-rollback sample. A failed probe does not prove release.
// Keep 250 ms of the two-second cancellation budget for the audit and reply.
func (t *target) waitForReader(pid int, settled <-chan struct{}) error {
	ctx, cancel := context.WithTimeout(context.Background(), 1750*time.Millisecond)
	defer cancel()
	var conn *sql.Conn
	defer func() {
		if conn != nil {
			conn.Close()
		}
	}()
	for {
		if conn == nil {
			// A cancelling transaction can still own a slot. Retry the observation
			// only, under the same physical connection quotas as ordinary reads.
			var err error
			conn, err = t.ro.Conn(ctx)
			if err == nil && settled != nil {
				select {
				case <-settled:
					settled = nil
				case <-ctx.Done():
					return ctx.Err()
				}
			}
		}
		if conn != nil {
			var held bool
			if err := conn.QueryRowContext(ctx, readerLocksSQL, pid).Scan(&held); err != nil {
				conn.Close()
				conn = nil
			} else if !held {
				return nil
			}
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(10 * time.Millisecond):
		}
	}
}
