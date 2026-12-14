package breadth

import (
	"context"
	"testing"
)

func TestRead(t *testing.T) {
	db := seed(t)
	ctx := context.Background()
	_, e := Build(ctx, db, "2025-01-04")
	check(t, e)
	for _, tc := range []struct {
		scope, code string
		list        []string
		n           int
	}{{"all", "", nil, 25}, {"industry", "BK001", nil, 1}, {"watchlist", "", []string{"000001", "000002"}, 2}} {
		q := Query{Date: "2025-01-04", Scope: tc.scope, Code: tc.code, Guest: tc.list}
		x, e := Read(ctx, db, q)
		check(t, e)
		if x["status"] != "ready" {
			t.Fatalf("%s: %v", q.Scope, x["status"])
		}
		if x["summary"].([]Result)[1]["above"] != tc.n || len(x["series"].([]Result)) != 60 {
			t.Fatal(tc)
		}
	}
}
func TestPage(t *testing.T) {
	db := seed(t)
	ctx := context.Background()
	_, e := Build(ctx, db, "2025-01-04")
	check(t, e)
	q := Query{Date: "2025-01-04", Scope: "all", Snapshot: "old", Period: 20, Page: 2, Metric: "high"}
	if _, e = Read(ctx, db, q); e != ErrConflict {
		t.Fatal("stale page accepted")
	}
	x, e := Read(ctx, db, Query{Date: q.Date, Scope: "all"})
	check(t, e)
	q.Snapshot = x["snapshot"].(string)
	x, e = Read(ctx, db, q)
	check(t, e)
	if x["total"] != 25 || len(x["items"].([]Result)) != 5 || x["items"].([]Result)[0]["code"] != "000021.SZ" {
		t.Fatal(x)
	}
}

func TestOwnerAndRevision(t *testing.T) {
	db := seed(t)
	ctx := context.Background()
	_, e := db.Exec(`insert into market_research.watch_stock values(30001,'000001','A','SZ','',null),(30002,'000002','B','SZ','',null) on conflict do nothing`)
	check(t, e)
	old, e := Build(ctx, db, "2025-01-04")
	check(t, e)
	q := Query{Date: "2025-01-04", Scope: "watchlist", Owner: 30001}
	a, e := Read(ctx, db, q)
	check(t, e)
	q.Snapshot = a["snapshot"].(string)
	q.Metric = "above"
	q.Period = 20
	q.Page = 1
	p, e := Read(ctx, db, q)
	check(t, e)
	if p["items"].([]Result)[0]["code"] != "000001.SZ" {
		t.Fatal(p)
	}
	q.Owner = 30002
	if _, e = Read(ctx, db, q); e != ErrConflict {
		t.Fatal("identity reuse")
	}
	q.Owner = 30001
	q.Guest = []string{"000002"}
	if q.Valid(true) {
		t.Fatal("guest override")
	}
	_, e = db.Exec(`with r as (insert into market_ingest.daily_revision(source,dataset,trade_date,field_version,visible_at,row_count,fingerprint) values ('daoshare','index_weight','2025-01-04',1,now(),1,'partial') returning id)
 insert into market_ingest.daily_revision_row select id,1,'000300.SH','{"con_code":"000001.SZ"}' from r`)
	check(t, e)
	newV, e := Build(ctx, db, "2025-01-04")
	check(t, e)
	if newV == old {
		t.Fatal("revision not rebuilt")
	}
	for _, pool := range indices[1:] {
		x, e := Read(ctx, db, Query{Date: q.Date, Scope: "index", Code: pool})
		check(t, e)
		if x["status"] != "missing" {
			t.Error("partial index treated as complete", pool)
		}
	}
}

func TestFullIndicesAndRollback(t *testing.T) {
	db := seed(t)
	ctx := context.Background()
	_, e := db.Exec(`with r as (insert into market_ingest.daily_revision(source,dataset,trade_date,field_version,visible_at,row_count,fingerprint) values('daoshare','index_weight','2025-01-04',1,now(),1800,'complete') returning id)
 insert into market_ingest.daily_revision_row select id,row_number() over(),code,jsonb_build_object('con_code',lpad(j::text,6,'0')||'.SZ') from r,(values('000300.SH',300),('000905.SH',500),('000852.SH',1000)) v(code,n),lateral generate_series(1,n)j`)
	check(t, e)
	v, e := Build(ctx, db, "2025-01-04")
	check(t, e)
	for _, code := range indices[1:] {
		q := Query{Date: "2025-01-04", Scope: "index", Code: code}
		x, e := Read(ctx, db, q)
		check(t, e)
		if x["summary"].([]Result)[3]["above"] != 25 || x["series"].([]Result)[58]["status"] != "missing" {
			t.Fatal(code)
		}
		q.Snapshot = x["snapshot"].(string)
		q.Metric = "low"
		q.Page = 1
		q.Period = 250
		page, e := Read(ctx, db, q)
		check(t, e)
		if page["total"] != 0 {
			t.Fatal("zero count")
		}
	}
	_, e = db.Exec("update market_ingest.batch set status='partial',last_attempt_at=clock_timestamp() where trade_date='2025-01-04' and dataset='daily'")
	check(t, e)
	defer func() {
		_, e := db.Exec("update market_ingest.batch set status='complete',last_attempt_at=clock_timestamp() where trade_date='2025-01-04' and dataset='daily'")
		check(t, e)
	}()
	if _, e = Build(ctx, db, "2025-01-04"); e == nil {
		t.Fatal("published partial data")
	}
	var active string
	check(t, db.QueryRow("select version from breadth.current").Scan(&active))
	if active != v {
		t.Fatal("lost last good version")
	}
}

func TestStaleAndInvalid(t *testing.T) {
	db := seed(t)
	ctx := context.Background()
	_, e := Build(ctx, db, "2025-01-04")
	check(t, e)
	q := Query{Date: "2025-01-04", Scope: "industry", Code: "UNKNOWN"}
	if _, e = Read(ctx, db, q); e != ErrInvalid {
		t.Error("unknown industry accepted")
	}
	_, e = db.Exec("update market_ingest.batch set last_attempt_at=clock_timestamp() where trade_date='2025-01-04' and dataset='daily'")
	check(t, e)
	x, e := Read(ctx, db, Query{Date: q.Date, Scope: "all"})
	check(t, e)
	if x["status"] != "stale" {
		t.Error("revised input not marked stale")
	}
}

func TestNoSamplesOrPrevious(t *testing.T) {
	empty := counts{}.summary(20, counts{})
	zero := counts{eligible: 4}.summary(20, counts{})
	if empty["pct"] != nil || zero["pct"] != float64(0) || zero["delta_pp"] != nil {
		t.Fatal(empty, zero)
	}
	for _, q := range []Query{
		{Date: "2025-01-04", Scope: "all", Metric: "low", Period: 5, Page: 1, Snapshot: "v"},
		{Date: "2025-01-04", Scope: "watchlist", Guest: []string{"invalid"}},
		{Date: "2025-01-04", Scope: "index", Code: "000001.SH"},
	} {
		if q.Valid(q.Metric != "") {
			t.Fatal(q)
		}
	}
}
