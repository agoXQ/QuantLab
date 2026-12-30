package marketingest

import (
	"database/sql"
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"
)

func TestDatedName(t *testing.T) {
	dsn := os.Getenv("MARKET_INGEST_TEST_DSN")
	if dsn == "" {
		t.Skip("requires isolated database")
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
	d, _ := time.Parse(time.DateOnly, "2024-03-28")
	rows := []map[string]any{{"ts_code": "300750.SZ", "name": "ABC", "trade_date": "20240328"}}
	if e = s.SaveSession(ctx, "bak_basic", d, rows); e != nil {
		t.Fatal(e)
	}
	id, e := LatestSnapshot(ctx, db, DailySource)
	if e != nil {
		t.Fatal(e)
	}
	check := func(id int64, want string) {
		t.Helper()
		var q []SecurityNameQuery
		for _, day := range []time.Time{d, d.AddDate(0, 0, 1)} {
			q = append(q, SecurityNameQuery{Code: "300750", Date: day.Format(time.DateOnly), Cutoff: VisibilityCutoff(day)})
		}
		q = append(q, SecurityNameQuery{Code: "300750", Date: "2024-03-28", Cutoff: VisibilityCutoff(d).Add(-time.Microsecond)})
		out, err := SecurityNames(ctx, db, DailySource, id, q)
		if err != nil || out[0] != want || out[1] != "" || out[2] != "" {
			t.Fatalf("date-specific identity %v %v", out, err)
		}
	}
	check(id, "ABC")
	check(0, "")
	other := []map[string]any{{"ts_code": "300750.SZ", "name": "XYZ", "trade_date": "20240328"}}
	if e = s.SaveSession(ctx, "bak_daily_name", d, other); e != nil {
		t.Fatal(e)
	}
	next, e := LatestSnapshot(ctx, db, DailySource)
	if e != nil {
		t.Fatal(e)
	}
	check(next, "")
	check(id, "ABC")

	if e = s.SaveSession(ctx, "bak_basic", d, append(rows, rows...)); e == nil {
		t.Fatal("duplicate accepted")
	}
}
func TestSZSENameProjection(t *testing.T) {
	dsn := os.Getenv("QL45_NAMES")
	path := os.Getenv("QL45_SZSE")
	if dsn == "" || path == "" {
		t.Skip("requires checked SZSE daily archives")
	}
	if !strings.HasPrefix(dsn, "postgres://postgres@127.0.0.1:") {
		t.Fatal("isolated database required")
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
	var input []struct {
		Day, Digest string
		Rows        [][2]string
	}
	data, e := os.ReadFile(path)
	if e != nil {
		t.Fatal(e)
	}
	if e = json.Unmarshal(data, &input); e != nil || len(input) != 11 {
		t.Fatal("incomplete archive", e, len(input))
	}
	total := 0
	for _, day := range input {
		d, e := time.Parse(time.DateOnly, day.Day)
		if e != nil {
			t.Fatal(e)
		}
		var rows []map[string]any
		for _, r := range day.Rows {
			if !strings.HasPrefix(r[0], "0") && !strings.HasPrefix(r[0], "3") {
				continue
			}
			rows = append(rows, map[string]any{"trade_date": d.Format("20060102"), "ts_code": r[0] + ".SZ", "name": r[1], "digest": day.Digest})
		}
		if e = s.SaveSession(ctx, "szse_margin_name", d, rows); e != nil {
			t.Fatal(day.Day, e)
		}
		total += len(rows)
	}
	t.Log("rows", total)
}
