package marketingest

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	_ "github.com/lib/pq"
)

func TestHistoricalDayReplacementIsAtomic(t *testing.T) {
	dsn := os.Getenv("MARKET_INGEST_TEST_DSN")
	if dsn == "" {
		t.Skip("set MARKET_INGEST_TEST_DSN to a disposable database")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	store, err := Open(ctx, db, fmt.Sprintf("test-atomic-day-%d", time.Now().UnixNano()))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	if other, err := Open(ctx, db, "test-lock"); err == nil {
		other.Close()
		t.Fatal("another writer acquired the ingestion lock")
	}
	if err := store.Reserve(ctx, 1); err != nil {
		t.Fatal(err)
	}
	if err := store.Reserve(ctx, 1); !errors.Is(err, ErrBudget) {
		t.Fatalf("expected a persisted request limit, got %v", err)
	}
	date := time.Date(2021, time.December, 6, 0, 0, 0, 0, time.UTC)
	row := map[string]any{"ts_code": "000001.SZ", "close": 12.25}
	if err := store.Save(ctx, "daily", date, []map[string]any{row}); err != nil {
		t.Fatal(err)
	}
	bad := map[string]any{"ts_code": "000001.SZ", "close": 19}
	if err := store.Save(ctx, "daily", date, []map[string]any{bad, bad}); err == nil {
		t.Fatal("expected duplicated constituent to abort replacement")
	}
	var count int
	var close float64
	err = db.QueryRowContext(ctx, `SELECT count(*), max(close)
		FROM market_ingest.daily_price WHERE source=$1 AND trade_date=$2`, store.source, date).Scan(&count, &close)
	if err != nil || count != 1 || close != 12.25 {
		t.Fatalf("failed replacement changed observations: count=%d close=%v error=%v", count, close, err)
	}
	if err := store.RecordPending(ctx, "daily", date, "empty", "test"); err != nil {
		t.Fatal(err)
	}
	dates, err := store.CompleteDates(ctx, "daily", date, date)
	if err != nil || len(dates) != 0 {
		t.Fatalf("failed refresh should remain pending: dates=%v error=%v", dates, err)
	}
	var rowCount int
	var lastSuccess time.Time
	err = db.QueryRowContext(ctx, `SELECT row_count, last_success_at
		FROM market_ingest.batch WHERE source=$1 AND dataset='daily' AND trade_date=$2`, store.source, date).Scan(&rowCount, &lastSuccess)
	if err != nil || rowCount != 1 || lastSuccess.IsZero() {
		t.Fatalf("failed refresh lost last-success state: count=%d time=%v error=%v", rowCount, lastSuccess, err)
	}
}

func TestExpandedDailyFieldsReplaceOldCheckpoints(t *testing.T) {
	dsn := os.Getenv("MARKET_INGEST_TEST_DSN")
	if dsn == "" {
		t.Skip("set MARKET_INGEST_TEST_DSN to a disposable database")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	store, err := Open(ctx, db, fmt.Sprintf("test-field-version-%d", time.Now().UnixNano()))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	date := time.Date(2025, time.December, 10, 0, 0, 0, 0, time.UTC)
	if _, err := db.ExecContext(ctx, recordBatch, store.source, "moneyflow_dc", date, "complete", 1, "", 1); err != nil {
		t.Fatal(err)
	}
	dates, err := store.CompleteDates(ctx, "moneyflow_dc", date, date)
	if err != nil || len(dates) != 0 {
		t.Fatalf("old field version counted as complete: %v, %v", dates, err)
	}
	attempts, err := store.HistoricalAttempts(ctx, "moneyflow_dc", date, date)
	if err != nil || attempts[date.Format(time.DateOnly)] != "" {
		t.Fatalf("old field version was not eligible for scheduled backfill: %v, %v", attempts, err)
	}
	if err := store.Save(ctx, "moneyflow_dc", date, []map[string]any{
		{"ts_code": "600000.SH", "net_amount": 8, "buy_elg_amount": -12.5},
	}); err != nil {
		t.Fatal(err)
	}
	if err := store.Save(ctx, "suspend_d", date, nil); err != nil {
		t.Fatal(err)
	}
	var net, superLarge float64
	err = db.QueryRowContext(ctx, `SELECT net_amount,super_large_net FROM market_ingest.money_flow
		WHERE source=$1 AND trade_date=$2 AND code='600000.SH'`, store.source, date).Scan(&net, &superLarge)
	if err != nil || net != 80000 || superLarge != -125000 {
		t.Fatalf("unexpected net flows in yuan: %v, %v, %v", net, superLarge, err)
	}
	for _, dataset := range []string{"moneyflow_dc", "suspend_d"} {
		dates, err := store.CompleteDates(ctx, dataset, date, date)
		if err != nil || !dates[date.Format(time.DateOnly)] {
			t.Fatalf("new field version or valid empty event day not complete for %s: %v, %v", dataset, dates, err)
		}
	}
}

func TestDailyPublicationKeepsCommittedRevisions(t *testing.T) {
	dsn := os.Getenv("MARKET_INGEST_TEST_DSN")
	if dsn == "" {
		t.Skip("set MARKET_INGEST_TEST_DSN to a disposable database")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	store, err := Open(ctx, db, fmt.Sprintf("test-daily-publication-%d", time.Now().UnixNano()))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	date := time.Date(2026, time.December, 7, 0, 0, 0, 0, time.UTC)
	for _, closePrice := range []float64{12.25, 15, 15} {
		if err := store.Save(ctx, "daily", date, []map[string]any{{"ts_code": "000001.SZ", "close": closePrice}}); err != nil {
			t.Fatal(err)
		}
	}
	var revisions int
	err = db.QueryRowContext(ctx, `SELECT count(*) FROM market_ingest.daily_revision WHERE source=$1 AND dataset='daily' AND trade_date=$2`, store.source, date).Scan(&revisions)
	if err != nil || revisions != 2 {
		t.Fatalf("publication must keep two immutable revisions and deduplicate retries: %d (%v)", revisions, err)
	}
}

func TestDailyPublicationVisibilityCoverageAndRollback(t *testing.T) {
	dsn := os.Getenv("MARKET_INGEST_TEST_DSN")
	if dsn == "" {
		t.Skip("set MARKET_INGEST_TEST_DSN to a disposable database")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	source := fmt.Sprintf("test-visibility-%d", time.Now().UnixNano())
	store, err := Open(ctx, db, source)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	d0 := time.Date(2025, 1, 6, 0, 0, 0, 0, time.UTC)
	d1, d2 := d0.AddDate(0, 0, 1), d0.AddDate(0, 0, 2)
	if err := store.SaveCalendar(ctx, d0, d2, []time.Time{d0, d1, d2}); err != nil {
		t.Fatal(err)
	}
	// Publish the fixture calendar before the cutoff. An observed-only
	// calendar cannot establish a missing session in historical coverage.
	if _, err := db.ExecContext(ctx, "update market_ingest.daily_revision set visible_at=$1 where source=$2 and dataset='trade_cal'", d0.Add(-time.Hour), source); err != nil {
		t.Fatal(err)
	}
	row := func(c float64) []map[string]any {
		return []map[string]any{{"ts_code": "000001.SZ", "close": c, "vol": 100.0}}
	}
	if err := store.SaveWithVisibility(ctx, "daily", d0, d0.Add(9*time.Hour), row(10)); err != nil {
		t.Fatal(err)
	}
	pinned, err := LatestSnapshot(ctx, db, source)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.RecordPending(ctx, "daily", d0, "empty", "fixture"); err != nil {
		t.Fatal(err)
	}
	if got, err := LatestSnapshot(ctx, db, source); err != nil || got != pinned {
		t.Fatalf("empty refresh advanced snapshot: %d (%v)", got, err)
	}
	if err := store.SaveWithVisibility(ctx, "daily", d0, d1.Add(9*time.Hour), row(20)); err != nil {
		t.Fatal(err)
	}
	if err := store.SaveWithVisibility(ctx, "daily", d1, d2.Add(9*time.Hour), row(30)); err != nil {
		t.Fatal(err)
	}
	latest, err := LatestSnapshot(ctx, db, source)
	if err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		snapshot int64
		cutoff   time.Time
		expect   string
	}{
		{pinned, d2, `"close": 10`},
		{latest, d0, `"close": 10`},
		{latest, d1, `"close": 20`},
	} {
		items, err := DailyObservations(ctx, db, source, tt.snapshot, VisibilityCutoff(tt.cutoff),
			[]string{"daily"}, []string{d0.Format(time.DateOnly)}, []string{"000001.SZ"})
		found := false
		for _, item := range items {
			if !item.Published && strings.Contains(string(item.Payload), tt.expect) {
				found = true
			}
		}
		if err != nil || len(items) != 2 || !found {
			t.Fatalf("snapshot %d cutoff %s: got %+v (%v)", tt.snapshot, tt.cutoff, items, err)
		}
	}
	q := CoverageQuery{Source: source, Dataset: "daily", Start: d0, End: d2, AsOf: VisibilityCutoff(d1), Snapshot: latest, Limit: 2}
	page, err := Coverage(ctx, db, q)
	if err != nil || len(page) != 2 || page[0].State != "published" || page[1].State != "not_visible" {
		t.Fatalf("first coverage page: %+v (%v)", page, err)
	}
	q.After, _ = time.Parse(time.DateOnly, page[1].Date)
	page, err = Coverage(ctx, db, q)
	if err != nil || len(page) != 1 || page[0].State != "gap" || page[0].Date != d2.Format(time.DateOnly) {
		t.Fatalf("second coverage page: %+v (%v)", page, err)
	}
	// The rejection occurs after the current-table update was staged.
	if err := store.SaveWithVisibility(ctx, "daily", d0, time.Now().Add(time.Hour), row(99)); err == nil {
		t.Fatal("future visibility metadata committed")
	}
	var closePrice float64
	err = db.QueryRowContext(ctx, `SELECT close FROM market_ingest.daily_price WHERE source=$1 AND dataset='daily' AND trade_date=$2`, source, d0).Scan(&closePrice)
	if err != nil || closePrice != 20 {
		t.Fatalf("projection rollback failed: %v (%v)", closePrice, err)
	}
	if got, err := LatestSnapshot(ctx, db, source); err != nil || got != latest {
		t.Fatalf("failed publish advanced watermark: %d (%v)", got, err)
	}
	if err := store.Withdraw(ctx, "daily", d0); err != nil {
		t.Fatal(err)
	}
	afterWithdraw, err := LatestSnapshot(ctx, db, source)
	if err != nil {
		t.Fatal(err)
	}
	q.AsOf, q.Snapshot, q.After = time.Now().Add(time.Minute), afterWithdraw, time.Time{}
	page, err = Coverage(ctx, db, q)
	if err != nil || len(page) != 2 || page[0].State != "withdrawn" {
		t.Fatalf("withdrawal absent from new snapshot: %+v (%v)", page, err)
	}
	q.Snapshot = latest
	page, err = Coverage(ctx, db, q)
	if err != nil || len(page) != 2 || page[0].State != "published" {
		t.Fatalf("withdrawal rewrote old snapshot: %+v (%v)", page, err)
	}
}
