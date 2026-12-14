package breadth

import (
	"context"
	"database/sql"
	"fmt"
	domain "github.com/agoXQ/QuantLab/app/market/domain/breadth"
	"github.com/agoXQ/QuantLab/app/market/infrastructure/provider/tushare"
	"os"
	"strings"
	"testing"
	"time"
)

// Run only in a dedicated disposable database, separate from seed().
func TestCandidateCapacity(t *testing.T) {
	if os.Getenv("BREADTH_CAPACITY") != "1" {
		t.Skip("requires dedicated empty breadth_test")
	}
	db := fixture(t)
	ctx := context.Background()
	const end = "2025-01-04"
	var exists bool
	check(t, db.QueryRow("select exists(select 1 from market_ingest.session where trade_date='2024-03-01')").Scan(&exists))
	if !exists {
		_, e := db.Exec(`insert into market_ingest.session select 'daoshare',date '2024-03-01'+i,true from generate_series(0,309)i;
 insert into market_ingest.batch(source,dataset,trade_date,status,row_count) select 'daoshare',k,date '2024-03-01'+i,'complete',n from generate_series(0,309)i cross join (values('daily',5500),('dc_member',1),('index_daily',4),('suspend_d',0))v(k,n);
 insert into market_ingest.daily_price(source,dataset,trade_date,ts_code,close)
 select 'daoshare','daily',date '2024-03-01'+i,lpad(j::text,6,'0')||'.SZ',10+i from generate_series(0,309)i,generate_series(1,5500)j;
 insert into market_ingest.daily_price(source,dataset,trade_date,ts_code,close)
 select 'daoshare','index_daily',date '2024-03-01'+i,c,3000+i from generate_series(250,309)i,(values('000001.SH'),('000300.SH'),('000905.SH'),('000852.SH'))v(c);
 insert into market_ingest.sector_daily(source,trade_date,ts_code,category) select 'daoshare',date '2024-03-01'+i,'BK001','行业板块' from generate_series(250,309)i;
 insert into market_ingest.sector_member select 'daoshare',date '2024-03-01'+i,'BK001','000001.SZ','A' from generate_series(250,309)i;
 with r as (insert into market_ingest.daily_revision(source,dataset,trade_date,field_version,visible_at,row_count,fingerprint)
 select 'daoshare','adj_factor',date '2024-03-01'+i,1,now(),5500,'fixture' from generate_series(0,309)i returning id)
 insert into market_ingest.daily_revision_row select id,j,lpad(j::text,6,'0')||'.SZ','{"adj_factor":"1"}' from r,generate_series(1,5500)j;
 analyze;`)
		check(t, e)
	}
	start := time.Now()
	p, e := Audit(ctx, db, end, 60, 500)
	check(t, e)
	t.Log("audit", time.Since(start))
	var targets []Gap
	for _, g := range p.Gaps {
		if g.Dataset == "index_weight" {
			targets = append(targets, g)
		} else if g.Dataset != "bak_basic" {
			t.Fatal(g)
		}
	}
	x := Evidence{Source: "capacity", Revision: fmt.Sprint(time.Now().UnixNano()), From: p.From, Through: p.To}
	for j := 1; j <= 5500; j++ {
		c := fmt.Sprintf("%06d.SZ", j)
		x.Stocks = append(x.Stocks, domain.Listing{ID: c, Code: c, Name: c, From: "2024-03-01", Status: "L"})
	}
	h, e := SaveEvidence(ctx, db, p, x, digest(x))
	check(t, e)
	_, e = Fetch(ctx, db, p, p.Digest, targets, func(_ context.Context, _ string, params map[string]any, _ string) (*tushare.Response, error) {
		pool := params["index_code"].(string)
		day := params["end_date"].(string)
		d := tushare.ResponseData{Fields: strings.Split(fields["index_weight"], ","), Items: [][]any{}}
		if day != "20250104" {
			for j := 1; j <= map[string]int{"000300.SH": 300, "000905.SH": 500, "000852.SH": 1000}[pool]; j++ {
				d.Items = append(d.Items, []any{pool, day, fmt.Sprintf("%06d.SZ", j), 1.0})
			}
		}
		return &tushare.Response{Data: d}, nil
	})
	check(t, e)
	var before, after int64
	check(t, db.QueryRow("select pg_database_size(current_database())").Scan(&before))
	start = time.Now()
	v, e := Prepare(ctx, db, p, h, "")
	check(t, e)
	check(t, db.QueryRow("select pg_database_size(current_database())").Scan(&after))
	t.Log("build", time.Since(start), "database bytes", before, after)
	r, e := Reconcile(ctx, db, v)
	check(t, e)
	same, carried := 0, 0
	if len(r) != 60 {
		t.Fatal(len(r))
	}
	for _, row := range r {
		if row.Same+row.Carried != 3 || row.Missing != 0 || row.Benchmarks != 4 || row.Sectors != 1 {
			t.Fatal(row)
		}
		same += row.Same
		carried += row.Carried
	}
	t.Log("pool days", same, carried)
	check(t, Switch(ctx, db, v, "", false))
	defer func() { check(t, Switch(ctx, db, v, "", true)) }()
	checkPools(t, ctx, db)
}
func TestRetainedVersions(t *testing.T) {
	if os.Getenv("BREADTH_CAPACITY") != "1" {
		t.Skip("requires existing capacity fixture")
	}
	db := fixture(t)
	ctx := context.Background()
	var v string
	check(t, db.QueryRow("select version from breadth.candidate where previous='' order by created_at desc limit 1").Scan(&v))
	check(t, Switch(ctx, db, v, "", false))
	defer func() { check(t, Switch(ctx, db, v, "", true)) }()
	checkPools(t, ctx, db)
}
func checkPools(t *testing.T, ctx context.Context, db *sql.DB) {
	const end = "2025-01-04"
	for pool, n := range map[string]int{"000300.SH": 300, "000905.SH": 500, "000852.SH": 1000} {
		q := Query{Date: end, Scope: "index", Code: pool}
		started := time.Now()
		bounded, cancel := context.WithTimeout(ctx, 3*time.Second)
		a, e := Read(bounded, db, q)
		cancel()
		t.Log(pool, time.Since(started))
		if bounded.Err() == context.DeadlineExceeded {
			t.Fatal("index cold query exceeded three seconds", pool)
		}
		check(t, e)
		for _, point := range a["series"].([]Result) {
			for _, summary := range point["summary"].([]Result) {
				if summary["above"] != n || summary["eligible"] != n {
					t.Fatal(summary)
				}
			}
		}
		if a["membership_date"] != "2024-12-31" {
			t.Fatal(a["membership_date"])
		}
		q.Snapshot = a["snapshot"].(string)
		q.Page = 1
		q.Period = 250
		q.Metric = "high"
		detail, e := Read(ctx, db, q)
		check(t, e)
		if detail["total"] != n || detail["membership_date"] != a["membership_date"] {
			t.Fatal("details", pool)
		}
	}
}
