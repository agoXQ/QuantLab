package marketingest

import (
	"database/sql"
	"fmt"
	"os"
	"testing"
	"time"
)

func TestPublicationGuard(t *testing.T) {
	dsn := os.Getenv("MARKET_INGEST_TEST_DSN")
	if dsn == "" {
		t.Skip("isolated PostgreSQL required")
	}
	ctx := t.Context()
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	src := fmt.Sprintf("clock-%d", time.Now().UnixNano())
	s, err := Open(ctx, db, src)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	day := time.Date(2024, 1, 3, 0, 0, 0, 0, time.UTC)
	row := func(n int) []map[string]any { return []map[string]any{{"ts_code": "000001.SZ", "close": n, "vol": 1}} }
	save := func(h, n int) error {
		return s.SaveWithVisibility(ctx, "daily", day, day.Add(time.Duration(h)*time.Hour), row(n))
	}
	if e := save(8, 10); e != nil {
		t.Fatal(e)
	}
	if e := s.SaveWithVisibility(ctx, "daily", day, time.Now().Add(time.Hour), row(10)); e == nil {
		t.Error("future duplicate accepted")
	}
	if e := save(7, 10); e != nil {
		t.Fatal(e)
	}
	if e := save(9, 11); e != nil {
		t.Fatal(e)
	}
	before, _ := LatestSnapshot(ctx, db, src)
	for _, h := range []int{6, 9} {
		if e := save(h, 15); e == nil {
			t.Error("accepted conflicting chronology", h)
		}
	}
	if e := save(5, 11); e == nil {
		t.Error("correction moved before initial publication")
	}
	if e := s.Save(ctx, "daily", day, row(10)); e == nil {
		t.Error("stale refresh replaced correction")
	}
	after, _ := LatestSnapshot(ctx, db, src)
	if after != before {
		t.Error("conflict advanced frontier")
	}
	var close int
	if e := db.QueryRow("select close from market_ingest.daily_price where source=$1", src).Scan(&close); e != nil || close != 11 {
		t.Error("projection polluted", e)
	}
	if e := s.Withdraw(ctx, "daily", day); e != nil {
		t.Fatal(e)
	}
	if e := s.Save(ctx, "daily", day, row(11)); e == nil {
		t.Error("revived withdrawal without evidence")
	}
	if e := save(7, 10); e == nil {
		t.Error("revived withdrawn input")
	}
}

func TestEvidenceBatch(t *testing.T) {
	d := time.Date(2026, 6, 30, 0, 0, 0, 0, time.UTC)
	close := d.Add(7 * time.Hour)
	a, b := close.Add(-time.Minute), close.Add(time.Minute)
	if v := batchVisibility([]time.Time{b, a}); v == nil || !v.Equal(b) {
		t.Fatal("mixed batch visible early")
	}
	if batchVisibility([]time.Time{a, {}}) != nil {
		t.Fatal("missing evidence")
	}
	if cutoff := DecisionCutoff(d, &d, true); !cutoff.Equal(d) {
		t.Fatal("explicit midnight")
	}
	if cutoff := DecisionCutoff(d, &b, true); !cutoff.Equal(close) {
		t.Fatal("index cap")
	}
	seg := map[string]any{"ts_code": "300750.SZ", "bz_item": "电池", "segment_type": "I", "end_date": "20260630", "update_flag": "0"}
	row := map[string]any{"complete_segments": []string{"I", "P", "D"}, "original_sha256": fmt.Sprintf("%064x", 1), "ts_code": "300750.SZ", "actual_date": "2026-07-25", "segments": []map[string]any{seg}}
	check := func() *time.Time {
		return originalDisclosure(DailySource, "fina_mainbz/300750.SZ", d, []map[string]any{row})
	}
	if v := check(); v == nil || !v.Equal(VisibilityCutoff(d.AddDate(0, 0, 25))) {
		t.Fatal("original disclosure missing")
	}
	for key, value := range map[string]string{"update_flag": "1", "end_date": "20250630", "ts_code": "000001.SZ", "bz_item": ""} {
		old := seg[key]
		seg[key] = value
		if check() != nil {
			t.Error(key)
		}
		seg[key] = old
	}
	row["ann_date"] = "2026-08-01"
	if check() != nil {
		t.Fatal("later amendment")
	}
}
func TestRecheckArchive(t *testing.T) {
	dsn := os.Getenv("QLV_ARCHIVE")
	if dsn == "" {
		t.Skip("disposable archive required")
	}
	ctx := t.Context()
	db, e := sql.Open("postgres", dsn)
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	s, e := OpenExisting(ctx, db, DailySource)
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	for i := 0; i < 2; i++ {
		n := 0
		for _, symbol := range []string{"300750.SZ", "000001.SZ", "000002.SZ"} {
			count, e := s.RecheckDisclosures(ctx, "fina_mainbz/"+symbol, time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC), time.Date(2026, 12, 25, 0, 0, 0, 0, time.UTC))
			if e != nil {
				t.Fatal(e)
			}
			n += count
		}
		t.Logf("pass=%d appended=%d", i+1, n)
		if i == 1 && n != 0 {
			t.Fatal("not idempotent")
		}
	}
}
