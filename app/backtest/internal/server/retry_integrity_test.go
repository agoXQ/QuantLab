package server

import (
	"context"
	"database/sql"
	"os"
	"strings"
	"testing"
	"time"

	store "github.com/agoXQ/QuantLab/app/backtest/infrastructure/frozen"
	"github.com/agoXQ/QuantLab/app/backtest/pb"
	"github.com/lib/pq"
)

func TestRetryIntegrity(t *testing.T) {
	for _, tc := range []struct{ name, statement string }{
		{"bad manifest", "UPDATE replay_manifest SET manifest='changed'"},
		{"bad payload", "UPDATE replay_block SET payload='changed'"},
		{"detached part", "DELETE FROM replay_part"},
		{"lost block", "DELETE FROM replay_part; DELETE FROM replay_block"},
		{"no input", "DELETE FROM replay_ref"},
		{"lost credential", "UPDATE backtest_preflight SET body=NULL"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db, run, q, _ := retryFixture(t, true)
			run(tc.statement)
			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			defer cancel()
			r, e := retryPreview(ctx, db, db, 7, q, "v")
			if e != nil || r.GetReason() != "INPUT_SNAPSHOT_UNAVAILABLE" || r.GetPreviewId() != "" {
				t.Errorf("unusable input reissued: reason=%q issued=%v err=%v", r.GetReason(), r.GetPreviewId() != "", e)
			}
			var extra int
			if e = db.QueryRow("SELECT count(*) FROM replay_ref WHERE kind='preview'").Scan(&extra); e != nil || extra != 0 {
				t.Fatalf("dangling preview refs=%d err=%v", extra, e)
			}
		})
	}
}

func TestRetryExpiry(t *testing.T) {
	db, run, q, original := retryFixture(t, true)
	// Changing the latest price must never produce a different retry input.
	run("UPDATE market_bar SET close_price=20; UPDATE backtest_job SET finished_at=now()-interval '1 day'")
	for _, ttl := range []string{"", "bogus", "999ms", "25h", "24h"} {
		t.Setenv("QL_REPLAY_RETRY_TTL", ttl)
		r, e := retryPreview(t.Context(), db, db, 7, q, "v")
		if e != nil {
			t.Fatal(e)
		}
		if ttl == "24h" {
			if r.Reason != "INPUT_SNAPSHOT_UNAVAILABLE" || r.PreviewId != "" {
				t.Fatal("expired input was reissued")
			}
			continue
		}
		if r.PreviewId == "" || !strings.Contains(r.SummaryJson, strings.Trim(original.SummaryJson, "{}")) {
			t.Fatalf("ttl %q changed original identity", ttl)
		}
	}
	run("UPDATE backtest_job SET finished_at=NULL")
	r, e := retryPreview(t.Context(), db, db, 7, q, "v")
	if e != nil || r.PreviewId == "" {
		t.Fatal("missing finish time expired", e)
	}
}

func TestRetryConcurrentCollection(t *testing.T) {
	t.Run("legacy", func(t *testing.T) { checkRetryCollection(t, false) })
	t.Run("activated", func(t *testing.T) { checkRetryCollection(t, true) })
}

func checkRetryCollection(t *testing.T, activated bool) {
	db, run, q, _ := retryFixture(t, activated)
	run("UPDATE backtest_job SET finished_at=now()-interval '2 hours'")
	var pid int
	var schema string
	if e := db.QueryRow("SELECT pg_backend_pid(),current_schema()").Scan(&pid, &schema); e != nil {
		t.Fatal(e)
	}
	connect := func() *sql.DB {
		d, e := sql.Open("postgres", os.Getenv("QL_TEST_PG"))
		if e != nil {
			t.Fatal(e)
		}
		d.SetMaxOpenConns(1)
		t.Cleanup(func() { d.Close() })
		if _, e = d.Exec("SET search_path TO " + pq.QuoteIdentifier(schema)); e != nil {
			t.Fatal(e)
		}
		return d
	}
	observer := connect()
	blocker, e := connect().Begin()
	if e != nil {
		t.Fatal(e)
	}
	defer blocker.Rollback()
	if _, e = blocker.Exec("SELECT digest FROM replay_block FOR UPDATE"); e != nil {
		t.Fatal(e)
	}
	t.Setenv("QL_REPLAY_RETRY_TTL", "")
	run("SET lock_timeout = '50ms'")
	if r, err := retryPreview(t.Context(), db, db, 7, q, "v"); err != unavailable || r != nil {
		t.Errorf("temporary lock failure issued=%t err=%v", r.GetPreviewId() != "", err)
	}
	run("SET lock_timeout TO DEFAULT")
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	type response struct {
		r   *pb.PreflightResult
		err error
	}
	done := make(chan response, 1)
	go func() {
		r, e := retryPreview(context.WithValue(ctx, previewDeliveryKey{}, true), db, db, 7, q, "v")
		done <- response{r, e}
	}()
	// Wait for the block read, after the retry acquired the parent reference.
	for {
		var waiting bool
		if e = observer.QueryRowContext(ctx, "SELECT cardinality(pg_blocking_pids($1))>0", pid).Scan(&waiting); e != nil {
			t.Fatal(e)
		}
		if waiting {
			break
		}
		select {
		case x := <-done:
			t.Fatalf("retry skipped shared lock on payload (issued=%t, err=%v)", x.r.GetPreviewId() != "", x.err)
		case <-time.After(5 * time.Millisecond):
		}
	}
	t.Setenv("QL_REPLAY_RETRY_TTL", "1h")
	gc := store.Store{DB: observer}
	if e = gc.Collect(ctx); e != nil {
		t.Fatal(e)
	}
	if e = blocker.Commit(); e != nil {
		t.Fatal(e)
	}
	x := <-done
	if x.err != nil || x.r.GetPreviewId() == "" {
		t.Fatal("collector invalidated in-flight retry", x.err)
	}
	if e = gc.Collect(ctx); e != nil {
		t.Fatal(e)
	}
	var jobs, previews, blocks, bodies int
	e = db.QueryRow(`SELECT count(*) FILTER (WHERE kind='job'),
 count(*) FILTER(WHERE kind='preview' AND subject_id=$1::text),
 (SELECT count(*) FROM replay_block),
 (SELECT count(*) FROM backtest_preflight WHERE body IS NOT NULL AND id=$1::uuid AND delivery=1)
 FROM replay_ref`, x.r.PreviewId).Scan(&jobs, &previews, &blocks, &bodies)
	if e != nil || jobs != 0 || previews != 1 || blocks != 1 || bodies != 1 {
		t.Fatalf("job refs=%d preview refs=%d blocks=%d pending=%d err=%v", jobs, previews, blocks, bodies, e)
	}
}
