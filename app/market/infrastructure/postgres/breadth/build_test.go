package breadth

import (
	"context"
	"database/sql"
	"testing"
)

func seed(t *testing.T) *sql.DB {
	db := fixture(t)
	result, e := db.Exec(`insert into market_ingest.session select 'daoshare',date '2024-03-01'+i,true from generate_series(0,309)i on conflict do nothing;
 insert into market_ingest.batch(source,dataset,trade_date,status,row_count) select 'daoshare',k,date '2024-03-01'+i,'complete',n from generate_series(0,309)i cross join (values('daily',25),('dc_member',1),('index_daily',1))v(k,n) on conflict do nothing;
 insert into market_ingest.daily_price(source,dataset,trade_date,ts_code,close)
 select 'daoshare','daily',date '2024-03-01'+i,lpad(j::text,6,'0')||'.SZ',10+i from generate_series(0,309)i,generate_series(1,25)j on conflict do nothing;
 insert into market_ingest.sector_daily(source,trade_date,ts_code,category) values('daoshare','2025-01-04','BK001','行业板块') on conflict do nothing;
 insert into market_ingest.sector_member values ('daoshare','2025-01-04','BK001','000001.SZ','A') on conflict do nothing;
 insert into market_ingest.daily_price(source,dataset,trade_date,ts_code,close) values('daoshare','index_daily','2025-01-04','000300.SH',4000) on conflict do nothing;
 with r as (insert into market_ingest.daily_revision(source,dataset,trade_date,field_version,visible_at,row_count,fingerprint)
 select 'daoshare',k,date '2024-03-01'+i,1,now(),25,'x' from generate_series(0,309)i cross join (values ('adj_factor'),('stock_basic'))v(k)
 where not exists(select 1 from market_ingest.daily_revision where dataset=k and trade_date=date '2024-03-01'+i) returning id)
 insert into market_ingest.daily_revision_row select id,j,lpad(j::text,6,'0')||'.SZ','{"list_status":"L","list_date":"20240301","adj_factor":"1"}' from r,generate_series(1,25)j;`)
	check(t, e)
	// Fresh disposable databases have no statistics for the bulk insert.
	inserted, e := result.RowsAffected()
	check(t, e)
	if inserted > 0 {
		analyzeFixture(t, db)
	}
	return db
}

func analyzeFixture(t *testing.T, db *sql.DB) {
	t.Helper()
	_, e := db.Exec("analyze market_ingest.batch, market_ingest.daily_price, market_ingest.daily_revision, market_ingest.daily_revision_row, market_ingest.sector_daily, market_ingest.sector_member, market_ingest.session")
	check(t, e)
}

func TestScope(t *testing.T) {
	db := seed(t)
	ctx := context.Background()
	_, e := Build(ctx, db, "2025-01-04")
	check(t, e)
	x, e := Read(ctx, db, Query{Date: "2025-01-04", Scope: "industry", Code: "BK001"})
	check(t, e)
	series := x["series"].([]Result)
	bench := x["benchmarks"].(map[string]map[string]float64)
	if len(series) != 60 || series[58]["status"] != "missing" || series[59]["status"] != "ready" || len(bench["2025-01-03"]) != 0 || bench["2025-01-04"]["000300.SH"] != 4000 {
		t.Fatal("alignment")
	}
	for _, code := range []string{"000001", "000002"} {
		q := Query{Scope: "watchlist", Date: "2025-01-04", Guest: []string{code}}
		r, e := Read(ctx, db, q)
		check(t, e)
		q.Snapshot = r["snapshot"].(string)
		q.Period = 5
		q.Metric = "above"
		q.Page = 1
		page, e := Read(ctx, db, q)
		check(t, e)
		if page["total"] != 1 || page["items"].([]Result)[0]["code"] != code+".SZ" {
			t.Fatal("fixed list")
		}
	}
}
func TestBuild(t *testing.T) {
	db := seed(t)
	ctx := context.Background()
	v, e := Build(ctx, db, "2025-01-04")
	check(t, e)
	if v == "" {
		t.Fatal("no published version")
	}
	v2, e := Build(ctx, db, "2025-01-04")
	check(t, e)
	if v != v2 {
		t.Fatal("duplicate")
	}
	if _, e = Build(ctx, db, "2025-01-03"); e == nil {
		t.Fatal("late publish")
	}
	var n int
	check(t, db.QueryRow("select count(*) from breadth.feature where version=$1 and day='2025-01-04' and flags[4]=3", v).Scan(&n))
	if n != 25 {
		t.Fatal(n)
	}
}
