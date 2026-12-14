//go:build breadthfeed

package breadth

import (
	"context"
	"database/sql"
	"errors"
	_ "github.com/lib/pq"
	"os"
	"testing"
)

// Only the disposable rehearsal database. Injected conflicts never commit.
func TestBundleIsolation(t *testing.T) {
	dsn := os.Getenv("BREADTH_REHEARSAL_DSN")
	if dsn == "" {
		t.Skip("requires local breadth_stage rehearsal")
	}
	db, e := sql.Open("postgres", dsn)
	check(t, e)
	defer db.Close()
	var name string
	check(t, db.QueryRow("select current_database()").Scan(&name))
	if name != "breadth_stage" {
		t.Fatal(name)
	}
	ctx := context.Background()
	if _, e := ImportBundle(ctx, db, name, bundleEnd, "wrong"); !errors.Is(e, ErrInvalid) {
		t.Fatal(e)
	}
	if _, e := ImportBundle(ctx, db, "wrong", bundleEnd, bundleDigest); !errors.Is(e, ErrConflict) {
		t.Fatal(e)
	}
	var before string
	check(t, db.QueryRow("select version from breadth.current").Scan(&before))
	for _, tc := range []struct{ sql, want string }{
		{"insert into market_ingest.daily_price(source,dataset,trade_date,ts_code,close) values('daoshare','daily','2026-12-11','000001.SZ',-1)", "close price"},
		{"insert into market_ingest.session values('daoshare','2026-12-11',false)", "calendar"},
		{"insert into market_ingest.stock_suspension values('daoshare','2026-12-11','UNKNOWN','S','')", "suspension"},
		{"insert into market_ingest.sector_member values('daoshare','2026-12-11','BK0420.DC','UNKNOWN','')", "industry"},
		{"insert into market_ingest.daily_revision(source,dataset,trade_date,field_version,visible_at,row_count,fingerprint) values('daoshare','adj_factor','2026-12-11',1,now(),0,'bad')", "new historical revision requires reconciliation"},
	} {
		tx, e := db.Begin()
		check(t, e)
		_, e = tx.Exec(tc.sql)
		check(t, e)
		var got string
		check(t, tx.QueryRow("select breadth_feed.conflict()").Scan(&got))
		check(t, tx.Rollback())
		if got != tc.want {
			t.Errorf("conflict %q want %q", got, tc.want)
		}
	}
	tx, e := db.Begin()
	check(t, e)
	defer tx.Rollback()
	_, e = tx.Exec("insert into market_ingest.session values ('daoshare','2026-12-14',true)")
	check(t, e)
	var ok bool
	check(t, tx.QueryRow("select exists(select from breadth_feed.session where trade_date='2026-12-14' and is_open) and not exists(select from breadth_feed.daily_revision where trade_date='2026-12-14' and dataset='stock_basic')").Scan(&ok))
	if !ok {
		t.Fatal("reference roster cannot substitute for next session")
	}
	check(t, tx.Rollback())
	if _, e = Daily(ctx, db, name, "2026-12-14"); e == nil {
		t.Fatal("incomplete session published")
	}
	var after string
	check(t, db.QueryRow("select version from breadth.current").Scan(&after))
	stale, err := Read(ctx, db, Query{Date: "2026-12-14", Scope: "all"})
	check(t, err)
	if stale["status"] != "stale" || stale["as_of"] != bundleEnd {
		t.Fatal("old result mislabeled", stale["as_of"])
	}
	if before != after {
		t.Fatal("changed published version")
	}
}

func TestBundleResults(t *testing.T) {
	dsn := os.Getenv("BREADTH_REHEARSAL_DSN")
	if dsn == "" {
		t.Skip("requires isolated loaded database")
	}
	db, e := sql.Open("postgres", dsn)
	check(t, e)
	defer db.Close()
	const endReal = bundleEnd
	ctx := context.Background()
	var id string
	check(t, db.QueryRow("select version from breadth.current where as_of=$1", endReal).Scan(&id))
	v := storageVersion(id)
	pools, e := Reconcile(ctx, db, v)
	check(t, e)
	if len(pools) != 60 {
		t.Fatal("coverage")
	}
	same, carried := 0, 0
	for _, row := range pools {
		if row.Same+row.Carried != 3 || row.Missing != 0 || row.Benchmarks != 4 || row.Sectors != 496 {
			t.Fatal(row)
		}
		same += row.Same
		carried += row.Carried
	}
	t.Log("index days", same, carried)
	var cnt int
	check(t, db.QueryRow("select count(*) from breadth.total where version=$1 and gap=0 and factor=0 and n>0", v).Scan(&cnt))
	if cnt != 240 {
		t.Fatal(cnt)
	}
	qs := []Query{{Scope: "all"}, {Scope: "index", Code: "000300.SH"}, {Scope: "index", Code: "000905.SH"}, {Scope: "index", Code: "000852.SH"}, {Scope: "industry", Code: "BK0420.DC"}, {Scope: "watchlist", Guest: []string{"000001", "600000", "002998"}}}
	for _, q := range qs {
		q.Date = endReal
		r, e := Read(ctx, db, q)
		check(t, e)
		if r["status"] != "ready" || len(r["series"].([]Result)) != 60 {
			t.Fatal(q, r["status"])
		}
		for _, x := range r["series"].([]Result) {
			if x["status"] != "ready" {
				t.Fatal(q, x["date"], x["status"])
			}
		}
		t.Log(q.Scope, q.Code, "60 days")
		for _, m := range r["summary"].([]Result) {
			for _, k := range []string{"above", "high", "low"} {
				n, ok := m[k].(int)
				if !ok {
					continue
				}
				q.Page = 1
				q.Period = m["period"].(int)
				q.Metric = k
				q.Snapshot = r["snapshot"].(string)
				seen := map[string]bool{}
				for {
					page, e := Read(ctx, db, q)
					check(t, e)
					if page["total"] != n {
						t.Fatal("total", q, n, page["total"])
					}
					for _, item := range page["items"].([]Result) {
						code := item["code"].(string)
						if seen[code] {
							t.Fatal("duplicate", code)
						}
						seen[code] = true
					}
					if q.Page*20 >= n || k != "above" || q.Period != 20 {
						break
					}
					q.Page++
				}
				if q.Page*20 >= n && len(seen) != n {
					t.Fatal("item count", q)
				}
			}
		}
	}
}
