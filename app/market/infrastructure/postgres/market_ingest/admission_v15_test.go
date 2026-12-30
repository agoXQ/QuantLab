package marketingest

import (
	"database/sql"
	"os"
	"strings"
	"testing"
	"time"
)

func TestV15History(t *testing.T) {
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
	s, e := Open(ctx, db, DailySource)
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	d, _ := time.Parse(time.DateOnly, "2024-05-08")
	t.Run("independentClose", func(t *testing.T) {
		c := 3100.0
		q := ArchiveClose{Symbol: "sh.000001", Digest: strings.Repeat("f", 64), Dao: &c, Close: c}
		if e := s.SaveArchiveClose(ctx, d, []ArchiveClose{q}); e != nil {
			t.Fatal(e)
		}
		if e := s.SaveArchiveClose(ctx, d, []ArchiveClose{q}); e != nil {
			t.Fatal(e)
		}
		var n int
		if e := db.QueryRow("select count(*) from market_ingest.daily_revision where dataset='bao_index_close/000001.SH' and trade_date=$1", d).Scan(&n); e != nil || n != 1 {
			t.Fatal(e, n)
		}
	})
	t.Run("ambiguousName", func(t *testing.T) {
		date := d.Format(time.DateOnly)
		var rows []map[string]any
		for _, name := range []string{"甲", "乙"} {
			rows = append(rows, map[string]any{"ts_code": "000002.SZ", "start_date": date, "ann_date": date, "name": name})
		}
		if e := s.SaveNameHistory(ctx, d, d, map[string][]map[string]any{date: rows}); e != nil {
			t.Fatal(e)
		}
		id, e := LatestSnapshot(ctx, db, DailySource)
		if e != nil {
			t.Fatal(e)
		}
		a, e := SecurityNames(ctx, db, DailySource, id, []SecurityNameQuery{{Code: "000002", Date: date, Cutoff: VisibilityCutoff(d)}})
		if e != nil || len(a) != 0 {
			t.Fatal(e, a)
		}
	})
}
func TestUnboundReport(t *testing.T) {
	day, _ := time.Parse(time.DateOnly, "2024-12-31")
	seg := map[string]any{"ts_code": "300750.SZ", "end_date": "20241231", "segment_type": "P", "bz_item": "电池", "update_flag": "0"}
	row := map[string]any{"ts_code": "300750.SZ", "actual_date": "2025-03-21", "segments": []map[string]any{seg}}
	if originalDisclosure(DailySource, "fina_mainbz/300750.SZ", day, []map[string]any{row}) != nil {
		t.Fatal("unproven industry absence and original version")
	}
}

func TestConcurrentDistributionBatch(t *testing.T) {
	dsn := os.Getenv("MARKET_INGEST_TEST_DSN")
	if dsn == "" {
		t.Skip("requires isolated database")
	}
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx := t.Context()
	s, err := Open(ctx, db, DailySource)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	d, _ := time.Parse(time.DateOnly, "2023-01-09")
	rows := []map[string]any{{"ts_code": "000001.SZ", "unresolved": true}}
	start := make(chan struct{})
	done := make(chan error, 8)
	for range 8 {
		go func() { <-start; done <- s.SaveSession(ctx, "dividend_v2", d, rows) }()
	}
	close(start)
	for range 8 {
		if e := <-done; e != nil {
			t.Error(e)
		}
	}
	if t.Failed() {
		return
	}
	if e := s.Withdraw(ctx, "dividend_v2", d); e != nil {
		t.Fatal(e)
	}
	if e := s.SaveSession(ctx, "dividend_v2", d, rows); e == nil {
		t.Fatal("superseded data restored")
	}
	var live, gone int
	err = db.QueryRow("select count(*) filter(where not withdrawn),count(*) filter(where withdrawn) from market_ingest.daily_revision where dataset='dividend_v2' and trade_date=$1", d).Scan(&live, &gone)
	if err != nil || live != 1 || gone != 1 {
		t.Fatal(live, gone, err)
	}
}
