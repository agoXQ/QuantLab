package marketingest

import (
	"database/sql"
	"os"
	"testing"
	"time"
)

func TestForwardCalendarAndCorrection(t *testing.T) {
	dsn := os.Getenv("FILTER_TEST_DSN")
	if dsn == "" {
		t.Skip("dedicated fixture only")
	}
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx := t.Context()
	s, err := Open(ctx, db, "daoshare")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	day := time.Date(2026, 1, 16, 0, 0, 0, 0, time.UTC)
	save := func(dataset string, i int, rows ...map[string]any) {
		t.Helper()
		if err := s.Save(ctx, dataset, day.AddDate(0, 0, i-16), rows); err != nil {
			t.Fatal(err)
		}
	}
	for _, i := range []int{13, 14, 15, 16, 19} {
		row := map[string]any{"ts_code": "600001.SH", "close": 10.0}
		if i == 13 || i == 19 {
			save("daily", i, row, map[string]any{"ts_code": "688005.SH", "close": 37.35, "vol": 100.0})
		} else {
			save("daily", i, row)
		}
	}
	for _, i := range []int{14, 15} {
		save("suspend_d", i, map[string]any{"ts_code": "688005.SH", "suspend_type": "S", "suspend_timing": ""})
	}
	rows := []map[string]any{{"ts_code": "688005.SH", "suspend_type": "S", "suspend_timing": "09:30-09:30"}, {"ts_code": "600001.SH", "suspend_type": "S", "suspend_timing": "09:30-09:30"}}
	save("suspend_d", 16, rows...)
	save("suspend_d", 13, rows[1])
	var before int64
	if e := db.QueryRow("select max(id) from market_ingest.daily_revision where dataset='suspend_d' and trade_date='2026-01-16'").Scan(&before); e != nil {
		t.Fatal(e)
	}
	var ok bool
	if err := db.QueryRow("select to_regclass('market_ingest.forward_calendar') is not null").Scan(&ok); err != nil || !ok {
		t.Errorf("missing verified scheduling storage: %v", err)
	}
	start := time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC)
	plan := map[string]bool{"2026-12-31": true, "2027-01-01": false}
	for i := 0; i < 2; i++ {
		if err := s.SaveForwardCalendar(ctx, start, start.AddDate(0, 0, 1), plan); err != nil {
			t.Fatal(err)
		}
	}
	delete(plan, "2027-01-01")
	plan["2026-12-31"] = false
	if err := s.SaveForwardCalendar(ctx, start, start.AddDate(0, 0, 1), plan); err == nil {
		t.Fatal("incomplete plan overwrote known calendar")
	}
	if e := db.QueryRow("select is_open and revision=1 from market_ingest.forward_calendar where trade_date='2026-12-31'").Scan(&ok); e != nil || !ok {
		t.Fatal("revision changed", e)
	}
	d, e := s.Correct688005(ctx, 0)
	if e != nil || d.Published != 0 || d.Original != before || d.OriginalHash == d.NewHash {
		t.Fatal(d, e)
	}
	if _, e = s.Correct688005(ctx, before+1); e == nil {
		t.Fatal("accepted drift")
	}
	d, e = s.Correct688005(ctx, before)
	if e != nil || d.Published <= before {
		t.Fatal(d, e)
	}
	if repeat, e := s.Correct688005(ctx, before); e != nil || repeat.Published != 0 {
		t.Fatal(repeat, e)
	}
	if e := s.Save(ctx, "suspend_d", day, rows); e == nil {
		t.Fatal("old revision replaced correction")
	}
	if e := db.QueryRow(`select (select count(*)=2 from market_ingest.stock_suspension where ts_code='600001.SH' and suspend_timing='09:30-09:30') and
 (select count(*)=1 from market_ingest.daily_revision_row where revision_id=$1 and object_code='688005.SH' and payload->>'suspend_timing'='09:30-09:30')`, before).Scan(&ok); e != nil || !ok {
		t.Fatal("old revision or peer damaged", e)
	}
	var n int
	if e := db.QueryRow("select count(*) from market_ingest.stock_suspension where ts_code='688005.SH' and suspend_timing='' and trade_date='2026-01-16'").Scan(&n); e != nil || n != 1 {
		t.Errorf("missing full suspension: %d %v", n, e)
	}
}
