package marketingest

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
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
