package console

import (
	"context"
	"database/sql"
	"errors"
	"github.com/agoXQ/QuantLab/app/sqlconsole/internal/engine"
	"strconv"
	"time"
)

// The receipt is inserted before DML. A CLOSED marker from the resolver
// therefore excludes a late transaction even after a lost COMMIT reply.
func (i intent) insertReceipt(ctx context.Context, tx *sql.Tx, state string) (bool, error) {
	r, e := tx.ExecContext(ctx, `INSERT INTO ql_console.receipt
 (id,actor,target,generation,schema_name,table_name,relation_oid,action,expected,state)
 VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10) ON CONFLICT(id) DO NOTHING`,
		i.ID, i.Actor, i.Target, i.Generation, i.Schema, i.Table, i.OID, i.Action, i.Expected, state)
	if e != nil {
		return false, e
	}
	n, e := r.RowsAffected()
	return n == 1, e
}
func writeTx(ctx context.Context, t *target) (*sql.Tx, error) {
	if t.rw == nil {
		return nil, deny
	}
	tx, e := t.rw.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if e != nil {
		return nil, e
	}
	if e = configure(ctx, tx); e == nil {
		e = checkRole(ctx, tx, t.Database)
		if e == nil {
			var trusted bool
			e = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM ql_console.instance WHERE singleton AND target=$1 AND generation=$2 AND current_user=$3::name)
     AND NOT has_table_privilege('ql_console.instance','UPDATE,INSERT,DELETE,TRUNCATE')
 AND NOT has_any_column_privilege('ql_console.instance','UPDATE,INSERT')
 AND NOT has_table_privilege('ql_console.receipt','UPDATE,DELETE,TRUNCATE')
 AND NOT has_any_column_privilege('ql_console.receipt','UPDATE')`, t.ID, t.Generation, t.writer).Scan(&trusted)
			if e == nil && !trusted {
				e = deny
			}
		}
	}
	if e != nil {
		tx.Rollback()
		return nil, e
	}
	return tx, nil
}
func lock(ctx context.Context, tx *sql.Tx, i intent) error {
	var direct bool
	if e := tx.QueryRowContext(ctx, `SELECT has_table_privilege($1::oid,'UPDATE,DELETE')`, i.OID).Scan(&direct); e != nil {
		return e
	}
	stmt := "LOCK TABLE ONLY " + qualified(i.Schema, i.Table) + " IN SHARE ROW EXCLUSIVE MODE NOWAIT"
	if !direct {
		stmt = "SELECT ql_console.lock_" + strconv.FormatInt(i.OID, 10) + "()"
	}
	if _, e := tx.ExecContext(ctx, stmt); e != nil {
		return e
	}
	var held bool
	if e := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM pg_locks WHERE pid=pg_backend_pid() AND locktype='relation' AND relation=$1 AND mode='ShareRowExclusiveLock' AND granted)`, i.OID).Scan(&held); e != nil {
		return e
	}
	if !held {
		return stale
	}
	return nil
}

var uncertain = errors.New("uncertain receipt")

func (s *Service) applyTarget(parent context.Context, q request, t *target, i intent) (bool, error) {
	ctx, cancel := context.WithTimeout(parent, 2*time.Second)
	defer cancel()
	tx, e := writeTx(ctx, t)
	if e != nil {
		return false, e
	}
	var lockStart time.Time
	var timer *time.Timer
	defer func() {
		// Keep the watchdog armed until deferred Rollback has returned.
		if timer != nil {
			timer.Stop()
		}
		if s.onLocked != nil && !lockStart.IsZero() {
			s.onLocked(time.Since(lockStart))
		}
	}()
	defer tx.Rollback()
	ok, e := i.insertReceipt(ctx, tx, "APPLIED")
	if e != nil {
		return false, e
	}
	if !ok {
		return false, uncertain
	}
	// No control-store or user RPC is allowed while holding the target lock.
	// Reserve 200 ms of the 500 ms lock budget for network cancellation,
	// rollback and close. PostgreSQL cuts off one slow command first.
	const lockWindow = 300 * time.Millisecond
	short, stop := context.WithTimeout(ctx, lockWindow)
	defer stop()
	// Commit and Rollback have no context parameter. Also cancel the owning transaction if
	// the lock budget expires while the driver is waiting for the server.
	timer = time.AfterFunc(lockWindow, cancel)
	if _, e = tx.ExecContext(short, "SET LOCAL statement_timeout='250ms'; SET LOCAL idle_in_transaction_session_timeout='300ms'"); e != nil {
		return false, e
	}
	lockStart = time.Now()
	if e = lock(short, tx, i); e != nil {
		return false, e
	}
	if _, e = checkDatabaseRole(short, tx, t.Database, t.reader); e != nil {
		return false, e
	}
	table, e := t.inspect(short, tx, engine.Table{Table: i.Table, Schema: i.Schema}, true, true)
	if e != nil || table.OID != i.OID {
		return false, stale
	}
	p, e := engine.Parse(q.SQL, []engine.Table{table})
	if e != nil || p.Op != i.Action || len(p.Tables) != 1 {
		return false, stale
	}
	changes, versions, e := p.Preview(short, tx)
	if e != nil {
		return false, e
	}
	if len(changes) != i.Expected || s.snapshot(p, changes, versions) != i.Snap {
		return false, stale
	}
	if e = p.Apply(short, tx, changes); e != nil {
		return false, e
	}
	if e = short.Err(); e != nil {
		return false, e
	}
	if e = tx.Commit(); e != nil {
		return false, uncertain
	}
	return true, nil
}
func (s *Service) finish(ctx context.Context, id, rid, state string) error {
	tx, err := s.ctl.BeginTx(ctx, nil)
	if err != nil {
		return auditDown
	}
	defer tx.Rollback()
	i, err := load(ctx, tx, id)
	if err != nil {
		return err
	}
	if i.State == state {
		return nil
	}
	if i.State != "EXECUTING" && i.State != "UNKNOWN" {
		return stale
	}
	i.RID = rid
	if err = i.transition(ctx, tx, state); err != nil {
		return err
	}
	if tx.Commit() != nil {
		return auditDown
	}
	return nil
}
func (s *Service) applyIntent(ctx context.Context, q request, t *target, i intent) (object, error) {
	ok, err := s.applyTarget(ctx, q, t, i)
	state := "NOT_COMMITTED"
	if ok {
		state = "COMMITTED"
	} else if errors.Is(err, uncertain) {
		state = "UNKNOWN"
	}
	// A disconnected browser may already have cancelled ctx.
	report, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if e := s.finish(report, i.ID, i.RID, state); e != nil {
		return object{"state": "UNKNOWN", "action": i.Action, "actorId": i.Actor, "targetId": i.Target, "operationId": i.ID, "createdAt": s.now().UTC(), "updatedAt": s.now().UTC()}, nil
	}
	if !ok && state != "UNKNOWN" {
		return nil, databaseError(err)
	}
	return s.visibleOperations(ctx, q, &i)
}
