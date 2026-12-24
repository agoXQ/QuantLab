package breadth

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

func TestBusyPublication(t *testing.T) {
	db, w := directFixture(t)
	tx, e := db.Begin()
	check(t, e)
	defer tx.Rollback()
	_, e = tx.Exec("select pg_advisory_xact_lock(hashtext('quantlab.breadth.daily'))")
	check(t, e)
	_, e = Daily(context.Background(), w, "breadth_test", lastDay)
	if !errors.Is(e, ErrConflict) || !strings.Contains(e.Error(), "publication lock") {
		t.Fatalf("lost lock failure stage: %v", e)
	}
}

// Freeze the writer at the first feature write, then publish a fresh source
// observation on another connection. The original snapshot must remain visible.
func TestSourceMovedDuringPublication(t *testing.T) {
	db, w := directFixture(t)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	old, err := Daily(ctx, w, "breadth_test", lastDay)
	check(t, err)
	bump := func() {
		_, err := db.ExecContext(ctx, "update market_ingest.batch set last_attempt_at=clock_timestamp() where dataset='daily' and trade_date=$1", lastDay)
		check(t, err)
	}
	bump()
	tx, err := db.BeginTx(ctx, nil)
	check(t, err)
	defer tx.Rollback()
	_, err = tx.ExecContext(ctx, "lock table breadth.feature in share mode")
	check(t, err)
	ch := make(chan error, 1)
	go func() { _, err := Daily(ctx, w, "breadth_test", lastDay); ch <- err }()
	for {
		var waiting bool
		check(t, db.QueryRowContext(ctx, "select exists(select from pg_locks where relation='breadth.feature'::regclass and not granted)").Scan(&waiting))
		if waiting {
			break
		}
		select {
		case err := <-ch:
			t.Fatalf("early result %v", err)
		case <-time.After(10 * time.Millisecond):
		}
	}
	bump()
	check(t, tx.Rollback())
	if err = <-ch; !errors.Is(err, ErrConflict) {
		t.Fatalf("stale publication: %v", err)
	}
	var got string
	check(t, db.QueryRowContext(ctx, "select version from breadth.current where id").Scan(&got))
	if got != old {
		t.Fatal("published stale input")
	}
}
