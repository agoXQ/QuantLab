package marketingest

import (
	"database/sql"
	"os"
	"strings"
	"testing"
	"time"
)

func TestAdmission(t *testing.T) {
	d := time.Date(2024, 1, 3, 0, 0, 0, 0, time.UTC)
	if !hasRawBlockDataset("bao_index_close") {
		t.Error("no isolated close projection")
	}
	if !DecisionCutoff(d, nil, false).Equal(VisibilityCutoff(d)) {
		t.Error("wrong day end")
	}
	db, e := sql.Open("postgres", os.Getenv("MARKET_INGEST_TEST_DSN"))
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	if os.Getenv("MARKET_INGEST_TEST_DSN") == "" {
		t.Skip("requires isolated DB")
	}
	s, e := Open(t.Context(), db, DailySource)
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	rows := []map[string]any{{"ts_code": "000001.SH", "close": 3000.0}, {"ts_code": "000300.SH", "close": 3400.0}}
	if e = s.SaveWithVisibility(t.Context(), "bao_index_close", d, VisibilityCutoff(d), rows); e != nil {
		t.Fatal(e)
	}
}

func TestAdmissionNeverPromotePartial(t *testing.T) {
	if os.Getenv("MARKET_INGEST_TEST_DSN") == "" {
		t.Skip("requires isolated DB")
	}
	db, e := sql.Open("postgres", os.Getenv("MARKET_INGEST_TEST_DSN"))
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	ctx := t.Context()
	store, e := Open(ctx, db, DailySource)
	if e != nil {
		t.Fatal(e)
	}
	defer store.Close()
	var d time.Time
	if err := db.QueryRow(`select dt::date from generate_series('2024-02-01'::date,'2025-12-31'::date,interval '1 day') dt where not exists(select from market_ingest.daily_revision where dataset='tdx_index' and trade_date=dt::date) limit 1`).Scan(&d); err != nil {
		t.Fatal(err)
	}
	row := map[string]any{"ts_code": "880001.TDX", "trade_date": d.Format("20060102"), "name": "A", "idx_count": 1.0, "idx_type": "test"}
	if err := store.SaveSession(ctx, "tdx_index", d, []map[string]any{row}); err != nil {
		t.Fatal(err)
	}
	var at time.Time
	if err := db.QueryRow("select visible_at from market_ingest.daily_revision where dataset='tdx_index' and trade_date=$1 order by id desc limit 1", d).Scan(&at); err != nil {
		t.Fatal(err)
	}
	if !at.Equal(VisibilityCutoff(d)) {
		t.Error("historical catalogue still gated on collection")
	}
	row["name"] = "corrected"
	if err := store.SaveSession(ctx, "tdx_index", d, []map[string]any{row}); err != nil {
		t.Fatal(err)
	}
	var safe bool
	if err := db.QueryRow("select visible_at=observed_at from market_ingest.daily_revision where dataset='tdx_index' and trade_date=$1 order by id desc limit 1", d).Scan(&safe); err != nil || !safe {
		t.Error("correction moved back", err)
	}
	if err := store.SaveSession(ctx, "tdx_index", d, []map[string]any{row, row}); err == nil {
		t.Error("duplicate state accepted")
	}
}

func TestAdmissionStoredSession(t *testing.T) {
	dsn := os.Getenv("MARKET_INGEST_TEST_DSN")
	if dsn == "" {
		t.Skip("requires isolated DB")
	}
	db, e := sql.Open("postgres", dsn)
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	ctx := t.Context()
	store, e := Open(ctx, db, DailySource)
	if e != nil {
		t.Fatal(e)
	}
	defer store.Close()
	var d time.Time
	if err := db.QueryRow(`select dt::date from generate_series('2024-02-01'::date,'2025-12-31'::date,interval '1 day') dt where not exists(select from market_ingest.daily_revision where dataset='tdx_daily' and trade_date=dt::date) limit 1`).Scan(&d); err != nil {
		t.Fatal(err)
	}
	rows := []map[string]any{{"ts_code": "880730.TDX", "trade_date": d.Format("20060102"), "close": 110.0}}
	if e = store.Save(ctx, "tdx_daily", d, rows); e != nil {
		t.Fatal(e)
	}
	before, e := LatestSnapshot(ctx, db, DailySource)
	if e != nil {
		t.Fatal(e)
	}
	if e = store.SaveSession(ctx, "tdx_daily", d, rows); e != nil {
		t.Fatal(e)
	}
	after, e := LatestSnapshot(ctx, db, DailySource)
	if e != nil || after <= before {
		t.Fatal("existing historical price not admitted", e)
	}
	if e = store.SaveSession(ctx, "tdx_daily", d, rows); e != nil {
		t.Fatal(e)
	}
	again, e := LatestSnapshot(ctx, db, DailySource)
	if e != nil || again != after {
		t.Fatal("retry not idempotent", e)
	}
}

func TestCloseProjectionRejectsUnverifiedFields(t *testing.T) {
	d, _ := time.Parse(time.DateOnly, "2024-01-03")
	at := DecisionCutoff(d, nil, false)
	early := at.Add(-time.Microsecond)
	rows := []map[string]any{{"ts_code": "000001.SH", "close": 3000.0}, {"ts_code": "000300.SH", "close": 3400.0}}
	if validateBao(DailySource, d, &early, rows) == nil || validateBao(DailySource, d, &at, rows[:1]) == nil {
		t.Fatal("early or partial projection")
	}
	rows[1]["amount"] = 2.0
	if validateBao(DailySource, d, &at, rows) == nil {
		t.Fatal("amount leaked")
	}
}

func TestConflictingArchive(t *testing.T) {
	d, _ := time.Parse(time.DateOnly, "2024-01-03")
	digest := strings.Repeat("f", 64)
	c := 3100.0
	pair := []ArchiveClose{{Symbol: "sh.000001", Digest: digest, Close: 3100.0001, Dao: &c}, {Symbol: "sh.000300", Digest: digest, Close: c, Dao: &c}}
	store := &Store{source: DailySource}
	if err := store.SaveArchiveClose(t.Context(), d, pair); err == nil || err.Error() != "index source conflict\nmissing or conflicting index pair" {
		t.Fatal(err)
	}
}
