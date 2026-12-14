package breadth

import (
	"context"
	"fmt"
	"github.com/agoXQ/QuantLab/app/market/infrastructure/provider/tushare"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

func TestHistoryCommand(t *testing.T) {
	out, _ := exec.Command("go", "run", "../../../../../cmd/market-breadth", "-history", "-daily").CombinedOutput()
	if !strings.Contains(string(out), "select one action") {
		t.Fatalf("missing separate history action: %.90s", out)
	}
}
func TestHistoryImport(t *testing.T) {
	db, reader := directFixture(t)
	ctx := context.Background()
	const day = "2025-01-03"
	var id int64
	check(t, db.QueryRow("update market_ingest.daily_revision set trade_date='2023-01-03' where trade_date=$1 and dataset='stock_basic' returning id", day).Scan(&id))
	t.Cleanup(func() {
		_, e := db.Exec("update market_ingest.daily_revision set trade_date='2025-01-03' where id=$1", id)
		check(t, e)
		var installed bool
		check(t, db.QueryRow("select to_regclass('breadth.history_master') is not null").Scan(&installed))
		if installed {
			_, e = db.Exec("delete from breadth.history_master where day=$1", day)
			check(t, e)
		}
	})
	plan := func() Plan { p, e := Audit(ctx, db, lastDay, 60, 4); check(t, e); return p }
	p := plan()
	if _, e := Daily(ctx, reader, "breadth_test", lastDay); e == nil {
		t.Fatal("missing history accepted")
	}
	calls := 0
	source := func(_ context.Context, api string, params map[string]any, f string) (*tushare.Response, error) {
		calls++
		if api != "bak_basic" || params["trade_date"] != "20250103" {
			t.Fatal(api, params)
		}
		offset := params["offset"].(int)
		d := tushare.ResponseData{Fields: strings.Split(f, ","), HasMore: offset == 0, Count: 25}
		for j := offset + 1; j <= 25 && j <= offset+15; j++ {
			d.Items = append(d.Items, []any{fmt.Sprintf("%06d.SZ", j), "20250103", "旧名称", nil})
		}
		return &tushare.Response{Data: d}, nil
	}
	if _, e := ImportHistory(ctx, db, "wrong", p, p.Digest, source); e == nil {
		t.Fatal("wrong database")
	}
	if _, e := ImportHistory(ctx, db, "breadth_test", p, "bad", source); e == nil || calls != 0 {
		t.Fatal("unapproved request")
	}
	short, e := Audit(ctx, db, lastDay, 60, 1)
	check(t, e)
	if _, e := ImportHistory(ctx, db, "breadth_test", short, short.Digest, source); e == nil || calls != 1 {
		t.Errorf("request ceiling calls=%d err=%v", calls, e)
	}
	if plan().Digest != p.Digest {
		t.Fatal("partial import")
	}
	n, e := ImportHistory(ctx, db, "breadth_test", p, p.Digest, source)
	if e != nil || n != 1 {
		t.Fatalf("expected one verified day, got %d %v", n, e)
	}
	after := plan()
	if after.Digest == p.Digest {
		t.Error("audit ignored verified day")
	}
	for _, g := range after.Gaps {
		if g.Dataset == "bak_basic" {
			t.Error("unresolved", g)
		}
	}
	if _, e := ImportHistory(ctx, db, "breadth_test", p, p.Digest, source); e == nil || calls != 3 {
		t.Fatal("stale plan retried")
	}
	if n, e := ImportHistory(ctx, db, "breadth_test", after, after.Digest, source); n != 0 || e != nil || calls != 3 {
		t.Fatal("duplicate import", n, e)
	}
	_, e = Daily(ctx, reader, "breadth_test", lastDay)
	check(t, e)
	var nrows int
	check(t, db.QueryRow("select count(*) from breadth.feature where day=$1 and version=$2 and name='旧名称'", day, dailyRows).Scan(&nrows))
	if nrows != 25 {
		t.Fatal("historical names lost", nrows)
	}

	// A correction to the exact lifecycle revision must invalidate old verification.
	var revision int64
	check(t, db.QueryRow(`insert into market_ingest.daily_revision(source,dataset,trade_date,field_version,visible_at,row_count,fingerprint)
 values('daoshare','stock_basic','2025-01-04',1,now(),25,'correction') returning id`).Scan(&revision))
	t.Cleanup(func() {
		_, e := db.Exec("delete from market_ingest.daily_revision_row where revision_id=$1", revision)
		check(t, e)
		_, e = db.Exec("delete from market_ingest.daily_revision where id=$1", revision)
		check(t, e)
	})
	_, e = db.Exec(`insert into market_ingest.daily_revision_row select $1,j,lpad(j::text,6,'0')||'.SZ','{"list_status":"L","list_date":"20240301"}' from generate_series(1,25)j`, revision)
	check(t, e)
	revised := plan()
	if revised.History[day] != "" {
		t.Fatal("old verification used after correction")
	}
	if _, e = Daily(ctx, reader, "breadth_test", lastDay); e == nil {
		t.Fatal("published with missing evidence")
	}
	if n, e = ImportHistory(ctx, db, "breadth_test", revised, revised.Digest, source); e != nil || n != 1 {
		t.Fatalf("cannot refresh %d %v", n, e)
	}
	if _, e = Daily(ctx, reader, "breadth_test", lastDay); e != nil {
		t.Fatal(e)
	}
	// A withdrawn native day must neither fall back nor waste vendor requests.
	var withdrawn int64
	check(t, db.QueryRow(`insert into market_ingest.daily_revision(source,dataset,trade_date,field_version,visible_at,row_count,fingerprint,withdrawn)
 values('daoshare','stock_basic','2025-01-03',1,now(),0,'withdrawal',true) returning id`).Scan(&withdrawn))
	t.Cleanup(func() {
		_, e := db.Exec("delete from market_ingest.daily_revision where id=$1", withdrawn)
		check(t, e)
	})
	held := plan()
	before := calls
	if held.History[day] != "" {
		t.Fatal("withdrawn day restored from history")
	}
	if _, e = ImportHistory(ctx, db, "breadth_test", held, held.Digest, source); e == nil || calls != before {
		t.Fatalf("withdrawn day fetched %d pages", calls-before)
	}
	if _, e = Daily(ctx, reader, "breadth_test", lastDay); e == nil {
		t.Fatal("withdrawal ignored")
	}
	x, e := Read(ctx, reader, Query{Date: day, Scope: "all"})
	check(t, e)
	if x["summary"].([]Result)[1]["above"] != 25 {
		t.Fatal("lost last good publication")
	}

}

// Run after TestCandidateCapacity in a disposable database.
func TestHistoricalCapacity(t *testing.T) {
	if os.Getenv("BREADTH_HISTORY_CAPACITY") != "1" {
		t.Skip("requires dedicated capacity fixture")
	}
	db := fixture(t)
	ctx := context.Background()
	_, e := db.Exec(dailySchema)
	check(t, e)
	_, e = db.Exec(`with r as (insert into market_ingest.daily_revision(source,dataset,trade_date,field_version,visible_at,row_count,fingerprint)
 select 'daoshare','stock_basic','2025-01-05',1,now(),5500,'history-reference'
 where not exists(select 1 from market_ingest.daily_revision where dataset='stock_basic') returning id)
 insert into market_ingest.daily_revision_row select id,j,lpad(j::text,6,'0')||'.SZ','{"list_status":"L","list_date":"20240301"}' from r,generate_series(1,5500)j;
 analyze;`)
	check(t, e)
	codes := make([]string, 5500)
	for i := range codes {
		codes[i] = fmt.Sprintf("%06d.SZ", i+1)
	}
	calls := 0
	source := func(_ context.Context, api string, params map[string]any, fields string) (*tushare.Response, error) {
		if api != "bak_basic" {
			t.Fatal(api)
		}
		calls++
		start := params["offset"].(int)
		end := min(start+params["limit"].(int), len(codes))
		data := tushare.ResponseData{Fields: strings.Split(fields, ","), Count: 5500, HasMore: end < len(codes)}
		for _, code := range codes[start:end] {
			data.Items = append(data.Items, []any{code, params["trade_date"], code, "20240301"})
		}
		return &tushare.Response{Data: data}, nil
	}
	p, e := Audit(ctx, db, lastDay, 60, 700)
	check(t, e)
	start := time.Now()
	n, e := ImportHistory(ctx, db, "breadth_test", p, p.Digest, source)
	check(t, e)
	t.Log("verified days", n, "pages", calls, "elapsed", time.Since(start))
	if n+len(p.History) != 309 || calls != 2*n {
		t.Fatal("wrong coverage")
	}
	start = time.Now()
	v, e := Daily(ctx, db, "breadth_test", lastDay)
	check(t, e)
	t.Log("daily", time.Since(start))
	var count int
	check(t, db.QueryRow("select count(*) from breadth.total where version=$1 and n=5500 and above=5500", storageVersion(v)).Scan(&count))
	if count != 240 {
		t.Fatal(count)
	}
	again, e := Daily(ctx, db, "breadth_test", lastDay)
	check(t, e)
	if again != v {
		t.Fatal("version changed on replay")
	}
}
