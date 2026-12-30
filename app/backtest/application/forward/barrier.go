package forward

import (
	"context"
	"database/sql"
)

// Both paths take the same transaction lock. Archive has committed its reservation
// before it waits, so a newer creator will see it during the final read.
func lockStrategy(ctx context.Context, tx *sql.Tx, id int64) error {
	_, err := tx.ExecContext(ctx, "select pg_advisory_xact_lock($1::bigint)", -id)
	return err
}
func (s *Service) WaitForwardCreates(ctx context.Context, id int64) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err = lockStrategy(ctx, tx, id); err != nil {
		return err
	}
	return tx.Commit()
}
func (s *Service) available(ctx context.Context, id int64) error {
	r, ok := s.Resolver.(interface {
		ForwardAvailable(context.Context, int64) (bool, error)
	})
	if !ok {
		return issue(46008)
	}
	valid, err := r.ForwardAvailable(ctx, id)
	if err != nil {
		return issue(46008)
	}
	if !valid {
		return issue(46011)
	}
	return nil
}
