package console

import (
	"context"
	"database/sql"
	"time"
)

// Reconcile only resolves prior operations. It never executes an input statement.
// The control transaction claims one record at a time. The unique receipt in the
// target database orders the resolver and any delayed writer.
func (s *Service) Reconcile(ctx context.Context) error {
	for range 8 {
		more, err := s.resolveOne(ctx)
		if err != nil || !more {
			return err
		}
	}
	return nil
}
func (s *Service) resolveOne(ctx context.Context) (bool, error) {
	tx, err := s.ctl.BeginTx(ctx, nil)
	if err != nil {
		return false, auditDown
	}
	defer tx.Rollback()
	var id string
	err = tx.QueryRowContext(ctx, `SELECT id::text FROM ql_console.intent
 WHERE (state IN ('EXECUTING','UNKNOWN') AND attempts<6 AND next_check<=clock_timestamp())
 OR (state='PREVIEWED' AND expires_at<=clock_timestamp())
 ORDER BY expires_at FOR UPDATE SKIP LOCKED LIMIT 1`).Scan(&id)
	if err == sql.ErrNoRows {
		return false, nil
	}
	if err != nil {
		return false, auditDown
	}
	i, err := load(ctx, tx, id)
	if err != nil {
		return false, err
	}
	i.RID = newID()
	next := "EXPIRED"
	if i.State != "PREVIEWED" {
		next = s.probe(ctx, i)
		if next == "UNKNOWN" {
			if _, err = tx.ExecContext(ctx, `UPDATE ql_console.intent SET attempts=attempts+1,next_check=clock_timestamp()+interval '10 seconds' WHERE id=$1`, id); err != nil {
				return false, auditDown
			}
		}
	}
	if i.State != next {
		if err = i.transition(ctx, tx, next); err != nil {
			return false, err
		}
	}
	return true, tx.Commit()
}
func (s *Service) probe(ctx context.Context, i intent) string {
	t := s.targets[i.Target]
	if t == nil || t.Generation != i.Generation || t.rw == nil {
		return "UNKNOWN"
	}
	ctx, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	tx, err := writeTx(ctx, t)
	if err != nil {
		return "UNKNOWN"
	}
	defer tx.Rollback()
	// A missing row is not proof of rollback. Seal this UUID or wait for
	// the original transaction's authoritative receipt in a new snapshot.
	if _, err = i.insertReceipt(ctx, tx, "CLOSED"); err != nil {
		return "UNKNOWN"
	}
	var state string
	err = tx.QueryRowContext(ctx, `SELECT state FROM ql_console.receipt
 WHERE id=$1 AND actor=$2 AND target=$3 AND generation=$4 AND schema_name=$5
 AND table_name=$6 AND relation_oid=$7 AND action=$8 AND expected=$9`,
		i.ID, i.Actor, i.Target, i.Generation, i.Schema, i.Table, i.OID, i.Action, i.Expected).Scan(&state)
	if err != nil || tx.Commit() != nil {
		return "UNKNOWN"
	}
	switch state {
	case "CLOSED":
		return "NOT_COMMITTED"
	case "APPLIED":
		return "COMMITTED"
	}
	return "UNKNOWN"
}
