package breadth

import (
	"context"
	"database/sql"
	"os"
	"strings"
	"testing"
)

const lastDay = "2025-01-04"

func TestIndependentTables(t *testing.T) {
	db := fixture(t)
	_, e := db.Exec(dailySchema)
	check(t, e)
	var n int
	check(t, db.QueryRow("select count(*) from information_schema.tables where table_schema='breadth' and table_name in ('current','calendar','member','benchmark','total','feature','index_basis')").Scan(&n))
	if n != 7 {
		t.Fatalf("incomplete direct schema: %d", n)
	}
	if strings.Contains(dailySchema, "market_ingest") || strings.Contains(dailySchema, "source_page") {
		t.Fatal("migration touches other data")
	}
}

func directFixture(t *testing.T) (*sql.DB, *sql.DB) {
	db := seed(t)
	_, e := db.Exec(dailySchema)
	check(t, e)
	_, e = db.Exec(`insert into market_ingest.batch(source,dataset,trade_date,status,row_count)
 select 'daoshare','suspend_d',date '2024-03-01'+i,'complete',0 from generate_series(0,309)i on conflict do nothing;
 insert into market_ingest.daily_price(source,dataset,trade_date,ts_code,close)
 select 'daoshare','index_daily',date '2024-03-01'+i,c,3500+i from generate_series(249,309)i,(values('000001.SH'),('000300.SH'),('000905.SH'),('000852.SH'))v(c) on conflict do nothing;
 update market_ingest.batch set row_count=4 where dataset='index_daily' and trade_date>='2024-11-05';
 insert into market_ingest.sector_daily(source,trade_date,ts_code,category) select 'daoshare',date '2024-03-01'+i,'BK001','行业板块' from generate_series(249,309)i on conflict do nothing;
 insert into market_ingest.sector_member select 'daoshare',date '2024-03-01'+i,'BK001','000001.SZ','A' from generate_series(249,309)i on conflict do nothing;
 do $$ begin if not exists(select 1 from pg_roles where rolname='breadth_runner') then create role breadth_runner; end if; end $$;
 grant usage on schema breadth,market_ingest to breadth_runner;
 grant select on all tables in schema market_ingest to breadth_runner;
 grant select,insert,update,delete on all tables in schema breadth to breadth_runner;`)
	check(t, e)
	t.Cleanup(func() {
		_, e := db.Exec(`delete from market_ingest.batch where dataset='suspend_d' and trade_date between '2024-03-01' and '2025-01-04';
 delete from market_ingest.daily_price where dataset='index_daily' and trade_date between '2024-11-05' and '2025-01-04' and not (trade_date='2025-01-04' and ts_code='000300.SH');
 update market_ingest.batch set row_count=1,last_attempt_at=clock_timestamp() where dataset='index_daily' and trade_date between '2024-11-05' and '2025-01-04';
 delete from market_ingest.sector_daily where ts_code='BK001' and trade_date between '2024-11-05' and '2025-01-03';
 delete from market_ingest.sector_member where ts_code='BK001' and trade_date between '2024-11-05' and '2025-01-03'`)
		check(t, e)
	})
	// Commit GRANT before ANALYZE so autovacuum can update pg_class.
	analyzeFixture(t, db)
	dsn := os.Getenv("BREADTH_TEST_DSN")
	if strings.HasPrefix(dsn, "postgres") {
		if strings.Contains(dsn, "?") {
			dsn += "&"
		} else {
			dsn += "?"
		}
		dsn += "options=-crole%3Dbreadth_runner"
	} else {
		dsn += " options='-crole=breadth_runner'"
	}
	worker, e := sql.Open("postgres", dsn)
	check(t, e)
	t.Cleanup(func() { worker.Close() })
	var write bool
	check(t, worker.QueryRow("select has_table_privilege('market_ingest.daily_price','UPDATE') or has_table_privilege('market_ingest.daily_revision','INSERT')").Scan(&write))
	if write {
		t.Fatal("worker can mutate inputs")
	}
	return db, worker
}
func TestDaily(t *testing.T) {
	db, worker := directFixture(t)
	ctx := context.Background()
	if _, e := Daily(ctx, worker, "wrong", lastDay); e == nil {
		t.Error("wrong target accepted")
	}
	v, e := Daily(ctx, worker, "breadth_test", lastDay)
	check(t, e)
	if v == "" {
		t.Fatal("no publication")
	}
	again, e := Daily(ctx, worker, "breadth_test", lastDay)
	check(t, e)
	if again != v {
		t.Fatal("duplicate")
	}
	q := Query{Scope: "all", Date: lastDay}
	x, e := Read(ctx, worker, q)
	check(t, e)
	if x["status"] != "ready" || x["summary"].([]Result)[3]["above"] != 25 {
		t.Fatal("wrong summary", x["status"])
	}
	if _, e = Daily(ctx, worker, "breadth_test", "2025-01-03"); e == nil {
		t.Fatal("late version accepted")
	}
	// Force failure after feature rows have been replaced inside the transaction.
	_, e = db.Exec("revoke insert on breadth.total from breadth_runner; update market_ingest.batch set last_attempt_at=clock_timestamp() where dataset='daily' and trade_date='2025-01-04'")
	check(t, e)
	_, failed := Daily(ctx, worker, "breadth_test", lastDay)
	_, e = db.Exec("grant insert on breadth.total to breadth_runner")
	check(t, e)
	if failed == nil || !strings.Contains(failed.Error(), "permission denied") {
		t.Fatalf("expected rollup failure, got %v", failed)
	}
	prev, e := Read(ctx, worker, q)
	check(t, e)
	if prev["snapshot"] != x["snapshot"] || prev["summary"].([]Result)[3]["above"] != 25 {
		t.Fatal("partial update visible")
	}
	next, e := Daily(ctx, worker, "breadth_test", lastDay)
	check(t, e)
	if next == v {
		t.Fatal("revision ignored")
	}
	x, e = Read(ctx, worker, q)
	check(t, e)
	_, e = db.Exec("update market_ingest.batch set status='failed',last_attempt_at=clock_timestamp() where dataset='daily' and trade_date=$1", lastDay)
	check(t, e)
	t.Cleanup(func() {
		_, e := db.Exec("update market_ingest.batch set status='complete',last_attempt_at=clock_timestamp() where dataset='daily' and trade_date=$1", lastDay)
		check(t, e)
	})
	if _, e = Daily(ctx, worker, "breadth_test", lastDay); e == nil {
		t.Fatal("partial batch accepted")
	}
	y, e := Read(ctx, worker, q)
	check(t, e)
	if x["snapshot"] != y["snapshot"] || y["summary"].([]Result)[3]["above"] != 25 {
		t.Fatal("old version lost")
	}
}
func TestPreviousClose(t *testing.T) {
	db := seed(t)
	ctx := context.Background()
	_, e := Build(ctx, db, lastDay)
	check(t, e)
	q := Query{Scope: "all", Date: "2025-01-06"}
	x, e := Read(ctx, db, q)
	check(t, e)
	if x["status"] != "stale" || x["date"] != lastDay || len(x["summary"].([]Result)) != 4 {
		t.Fatal("previous close unavailable", x["date"], x["status"])
	}
	q.Snapshot = x["snapshot"].(string)
	q.Page = 1
	q.Period = 5
	q.Metric = "above"
	detail, e := Read(ctx, db, q)
	check(t, e)
	if detail["total"] != 25 {
		t.Fatal("wrong fallback details")
	}
}
