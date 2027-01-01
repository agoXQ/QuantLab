package marketdata

import (
	"context"
	"database/sql"
	"encoding/json"
	"os"
	"testing"
	"time"

	_ "github.com/lib/pq"
)

// Use only a disposable fixture DB. All fixtures, including DDL, roll back.
func benchmarkFixture(t *testing.T) *sql.Tx {
	t.Helper()
	dsn := os.Getenv("TREND_TEST_DSN")
	if dsn == "" {
		t.Skip("requires a disposable ql_trend_test database")
	}
	db, e := sql.Open("postgres", dsn)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { db.Close() })
	var database string
	if err := db.QueryRow("select current_database()").Scan(&database); err != nil || database != "ql_trend_test" {
		t.Fatal("use ql_trend_test only")
	}
	tx, e := db.Begin()
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { tx.Rollback() })
	schema, e := os.ReadFile("../../../market/infrastructure/postgres/market_ingest/schema.sql")
	if e != nil {
		t.Fatal(e)
	}
	if _, e = tx.Exec(string(schema)); e != nil {
		t.Fatal(e)
	}
	_, e = tx.Exec(`insert into market_ingest.session select 'daoshare',date '2020-01-01'+n,true from generate_series(1,10) n;
 insert into market_ingest.batch(source,dataset,trade_date,status) select source,'index_daily',trade_date,'complete' from market_ingest.session where source='daoshare' and trade_date>='2020-01-05';
 insert into market_ingest.daily_price(source,dataset,trade_date,ts_code,close)
 select source,dataset,trade_date,case when trade_date='2020-01-05' then '000001.SH' else '000300.SH' end,4000 from market_ingest.batch where source='daoshare';
 insert into market_ingest.daily_revision(source,dataset,trade_date,field_version,visible_at,row_count,fingerprint)
 select source,dataset,trade_date,1,now()-interval '1 day',1,'test' from market_ingest.batch where source='daoshare';
 insert into market_ingest.daily_revision_row select id,1,'000300.SH',jsonb_build_object('close',case when trade_date='2020-01-08' then 3999 else 4000 end) from market_ingest.daily_revision where source='daoshare';
 insert into market_ingest.daily_revision_row select id,2,'000300.SH','{"close":4000}' from market_ingest.daily_revision where trade_date='2020-01-07';
 insert into market_ingest.daily_revision(source,dataset,trade_date,field_version,visible_at,row_count,fingerprint,withdrawn,revision_scope)
 select source,dataset,trade_date,1,now(),0,'new',trade_date='2020-01-06',case when trade_date='2020-01-09' then 'partial' else 'full' end from market_ingest.batch where trade_date in ('2020-01-06','2020-01-09');`)
	if e != nil {
		t.Fatal(e)
	}
	return tx
}
func TestIndexCoverageBySymbol(t *testing.T) {
	tx := benchmarkFixture(t)
	q, e := os.ReadFile("../../../../deploy/production/index-coverage.sql")
	if e != nil {
		t.Fatal(e)
	}
	var expected, valid, missing, invalid int
	var gaps []byte
	var first, last time.Time
	if err := tx.QueryRow(string(q)).Scan(&expected, &valid, &missing, &invalid, &first, &last, &gaps); err != nil {
		t.Fatal(err)
	}
	var reasons map[string]string
	if err := json.Unmarshal(gaps, &reasons); err != nil || len(reasons) != 8 {
		t.Fatal(string(gaps))
	}
	for i, reason := range []string{"no_batch", "no_batch", "no_batch", "missing_code", "withdrawn", "revision_object_count", "projection_mismatch", "partial"} {
		if reasons[time.Date(2020, 1, 2+i, 0, 0, 0, 0, time.UTC).Format(time.DateOnly)] != reason {
			t.Fatal(string(gaps))
		}
	}
	if expected != 10 || valid != 2 || missing != 4 || invalid != 4 || first.Day() != 2 || last.Day() != 9 {
		t.Errorf("expected 2 trusted days, 4 missing, 4 invalid, gap Jan 2-9; got %d %d %d %d %s %s", expected, valid, missing, invalid, first, last)
	}
}
func TestBenchmarkRejectsUntrustedCloses(t *testing.T) {
	tx := benchmarkFixture(t)
	reader := BenchmarkReader{DB: tx}
	from := time.Date(2020, 1, 2, 0, 0, 0, 0, time.UTC)
	p, err := reader.Closes(context.Background(), from, from.AddDate(0, 0, 8))
	if err != nil {
		t.Fatal(err)
	}
	if len(p) != 1 || p[0].Date != "2020-01-10" || p[0].Close != 4000 {
		t.Fatalf("expected only Jan 10 (exclude withdrawn, duplicate, inconsistent, partial, outside); got %+v", p)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := reader.Closes(ctx, from, from); err == nil {
		t.Error("cancellation ignored")
	}
}

func TestBenchmarkRange(t *testing.T) {
	tx := benchmarkFixture(t)
	_, err := tx.Exec(`insert into market_ingest.daily_price(source,dataset,trade_date,ts_code,close)
 select 'daoshare','index_daily',date '2021-01-01'+n,'000300.SH',4000 from generate_series(0,1696)n;
 insert into market_ingest.daily_revision(source,dataset,trade_date,field_version,visible_at,row_count,fingerprint)
 select source,dataset,trade_date,1,now(),1,'range' from market_ingest.daily_price where trade_date>='2021-01-01';
 insert into market_ingest.daily_revision_row select id,1,'000300.SH','{"close":4000}' from market_ingest.daily_revision where trade_date>='2021-01-01';
 analyze market_ingest.daily_revision; analyze market_ingest.daily_price; analyze market_ingest.daily_revision_row;`)
	if err != nil {
		t.Fatal(err)
	}
	from := time.Date(2021, 1, 1, 0, 0, 0, 0, time.UTC)
	for _, n := range []int{0, 1, 242, 1697} {
		end := from.AddDate(0, 0, n-1)
		start := time.Now()
		points, err := (BenchmarkReader{DB: tx}).Closes(context.Background(), from, end)
		if err != nil || len(points) != n {
			t.Fatalf("n=%d got %d %v", n, len(points), err)
		}
		for i, p := range points {
			if p.Date != from.AddDate(0, 0, i).Format(time.DateOnly) {
				t.Fatal(i, p)
			}
		}
		t.Log(n, time.Since(start))
		if n == 242 || n == 1697 {
			plan, e := tx.Query("EXPLAIN (ANALYZE,BUFFERS) "+benchmarkSQL, from, end)
			if e != nil {
				t.Fatal(e)
			}
			for plan.Next() {
				var line string
				if e := plan.Scan(&line); e != nil {
					t.Fatal(e)
				}
				t.Log(line)
			}
			if plan.Err() != nil {
				t.Fatal(plan.Err())
			}
			plan.Close()
		}
	}
}
