package marketingest

import (
	"context"
	"database/sql"
	"encoding/json"
	"os"
	"reflect"
	"testing"
	"time"
)

func monthFixture(t *testing.T) (context.Context, *sql.DB, *Store, time.Time) {
	t.Helper()
	dsn := os.Getenv("CHART_MONTH_TEST_DSN")
	if dsn == "" {
		t.Skip("requires disposable month database")
	}
	ctx := context.Background()
	db, e := sql.Open("postgres", dsn)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { db.Close() })
	s, e := Open(ctx, db, "daoshare")
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(s.Close)
	day := time.Date(2026, 12, 18, 0, 0, 0, 0, time.UTC)
	save := func(k string, row map[string]any) {
		row["ts_code"] = "688017.SH"
		if e := s.Save(ctx, k, day, []map[string]any{row}); e != nil {
			t.Fatal(e)
		}
	}
	save("daily", map[string]any{"open": 9, "high": 11, "low": 8, "close": 10, "pre_close": 9})
	save("daily_basic", map[string]any{"pe_ttm": 12.345678, "pb": 0, "total_mv": 2})
	save("cyq_perf", map[string]any{"winner_rate": 0, "cost_50pct": 9.12})
	save("margin_detail", map[string]any{"rzmre": 31, "rzche": 10, "rzye": 30})
	save("moneyflow_dc", map[string]any{"buy_lg_amount": 2})
	save("bak_daily", map[string]any{"buying": 0, "selling": 3})
	save("dc_index", map[string]any{"ts_code": "BK", "idx_type": "行业板块", "up_num": 5, "down_num": 0})
	save("dc_member", map[string]any{"con_code": "688017.SH"})
	return ctx, db, s, day
}
func TestMonthPublishing(t *testing.T) {
	ctx, db, _, day := monthFixture(t)
	if _, e := db.Exec(monthDDL); e != nil {
		t.Fatal(e)
	}
	if _, e := RefreshChartMonth(ctx, db, day); e != nil {
		t.Fatal(e)
	}
	if ok, e := RefreshChartMonth(ctx, db, day); ok || e != nil {
		t.Fatal(ok, e)
	}
	var installed bool
	if err := db.QueryRow("select to_regclass('market_ingest.chart_month') is not null").Scan(&installed); err != nil {
		t.Fatal(err)
	}
	if !installed {
		t.Fatal("missing monthly publication storage")
	}
	var raw []byte
	if e := db.QueryRowContext(ctx, "select points from market_ingest.chart_month where symbol='688017.SH' and month=date_trunc('month',$1::date)", day).Scan(&raw); e != nil {
		t.Fatal(e)
	}
	var points []map[string]any
	if json.Unmarshal(raw, &points) != nil || len(points) != 1 || !reflect.DeepEqual(points[0]["winner"], float64(0)) || points[0]["pe"] != 12.345678 || points[0]["up"] != float64(5) {
		t.Fatal(string(raw))
	}
}
func TestMonthUnproven(t *testing.T) {
	ctx, db, _, day := monthFixture(t)
	if _, err := db.Exec(monthDDL); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("update market_ingest.daily_revision set dataset='hidden_daily' where dataset='daily'"); err != nil {
		t.Fatal(err)
	}
	defer db.Exec("update market_ingest.daily_revision set dataset='daily' where dataset='hidden_daily'")
	if _, err := RefreshChartMonth(ctx, db, day); err == nil {
		t.Fatal("published without daily revision")
	}
}
func TestMonthRead(t *testing.T) {
	ctx, db, s, day := monthFixture(t)
	if _, e := db.Exec(monthDDL); e != nil {
		t.Fatal(e)
	}
	if _, e := RefreshChartMonth(ctx, db, day); e != nil {
		t.Fatal(e)
	}
	read := func(flag string) string {
		t.Setenv("CHART_MONTH_READ", flag)
		b, e := (Dashboard{DB: db}).ChartContext(ctx, "688017", "2026-12-01", "2026-12-24", "", "", "chips,flow,board,valuation,margin")
		if e != nil {
			t.Fatal(e)
		}
		return string(b)
	}
	want := read("0")
	if got := read("1"); got != want {
		t.Fatal(got, want)
	}
	// In this disposable database only, simulate an inaccessible original projection.
	if _, e := db.Exec("alter table market_ingest.stock_daily_metric rename to hidden_metric"); e != nil {
		t.Fatal(e)
	}
	restore := func() { db.Exec("alter table if exists market_ingest.hidden_metric rename to stock_daily_metric") }
	defer restore()
	if read("1") != want {
		t.Fatal("miss")
	}
	restore()
	if e := s.Withdraw(ctx, "cyq_perf", day); e != nil {
		t.Fatal(e)
	}
	newResult := read("0")
	if newResult == want || read("1") != newResult {
		t.Fatal("stale withdrawal")
	}
	if ok, e := RefreshChartMonth(ctx, db, day); !ok || e != nil || read("1") != newResult {
		t.Fatal(ok, e)
	}
	if _, e := db.Exec("update market_ingest.chart_month set points='[{}]'"); e != nil {
		t.Fatal(e)
	}
	if read("1") != newResult {
		t.Fatal("checksum fallback")
	}
	if _, e := db.Exec("update market_ingest.daily_revision set revision_scope='partial' where dataset='daily'"); e != nil {
		t.Fatal(e)
	}
	defer db.Exec("update market_ingest.daily_revision set revision_scope='full' where dataset='daily'")
	if _, e := RefreshChartMonth(ctx, db, day); e == nil {
		t.Fatal("partial accepted")
	}
}
func TestMonthInterruption(t *testing.T) {
	ctx, db, s, day := monthFixture(t)
	if _, e := db.Exec(monthDDL); e != nil {
		t.Fatal(e)
	}
	if _, e := RefreshChartMonth(ctx, db, day); e != nil {
		t.Fatal(e)
	}
	if e := s.Save(ctx, "cyq_perf", day, []map[string]any{{"ts_code": "688017.SH", "winner_rate": 7}}); e != nil {
		t.Fatal(e)
	}
	lock, e := db.Begin()
	if e != nil {
		t.Fatal(e)
	}
	defer lock.Rollback()
	if _, e = lock.Exec("select pg_advisory_xact_lock(734819211,date '2026-12-01'-date '2000-01-01')"); e != nil {
		t.Fatal(e)
	}
	if _, e = RefreshChartMonth(ctx, db, day); e == nil {
		t.Fatal("concurrent writer")
	}
	lock.Rollback()
	// Simulate another revision becoming visible after packing, before CAS.
	if _, e = db.Exec(`create or replace function public.bump_revision() returns trigger language plpgsql security definer set search_path=pg_catalog as $$
 begin insert into market_ingest.daily_revision(source,dataset,trade_date,field_version,visible_at,row_count,fingerprint)
 values ('daoshare','daily','2026-12-18',1,clock_timestamp(),0,'race'); return null;end$$;
 create trigger bump after insert on market_ingest.chart_month for each statement execute function public.bump_revision()`); e != nil {
		t.Fatal(e)
	}
	drop := func() {
		db.Exec("drop trigger if exists bump on market_ingest.chart_month;drop function if exists public.bump_revision()")
	}
	defer drop()
	if _, e = RefreshChartMonth(ctx, db, day); e != ErrChartVersion {
		t.Fatal(e)
	}
	drop()
	if ok, e := RefreshChartMonth(ctx, db, day); !ok || e != nil {
		t.Fatal(ok, e)
	}
	var n int
	if e = db.QueryRow("select count(*) from market_ingest.chart_month").Scan(&n); e != nil || n != 1 {
		t.Fatal(n, e)
	}
	var write, read bool
	if e = db.QueryRow("select has_table_privilege('ql_chart_reader','market_ingest.chart_month','insert') or has_table_privilege('ql_chart_refresh','market_ingest.daily_revision','update'),has_table_privilege('ql_chart_reader','market_ingest.chart_manifest','select')").Scan(&write, &read); e != nil || write || !read {
		t.Fatal(e, write, read)
	}
}
