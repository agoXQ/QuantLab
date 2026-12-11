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
