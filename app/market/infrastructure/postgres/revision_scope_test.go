package postgres

import (
	"database/sql"
	"github.com/agoXQ/QuantLab/app/market/pb"
	"os"
	"testing"
)

func TestLimitOverlay(t *testing.T) {
	if os.Getenv("QL_TEST_PG") == "" {
		t.Skip("isolated PG required")
	}
	db, e := sql.Open("postgres", os.Getenv("QL_TEST_PG"))
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	tx, e := db.Begin()
	if e != nil {
		t.Fatal(e)
	}
	defer tx.Rollback()
	run := func(q string) {
		if _, e := tx.Exec(q); e != nil {
			t.Fatal(e)
		}
	}
	run(`create schema market_ingest;
 create temp table security(stock_code text,exchange text);
 insert into security values('600001','SSE'),('600002','SSE');
 create table market_ingest.daily_revision(id int,source text default 'daoshare',dataset text default 'stk_limit',trade_date date default '2020-01-02',visible_at timestamptz default now(),withdrawn boolean default false,revision_scope text);
 create table market_ingest.daily_revision_row(revision_id int,object_code text,payload jsonb);
 insert into market_ingest.daily_revision(id,revision_scope) values(1,'partial');
 insert into market_ingest.daily_revision_row values(1,'600001.SH','{"ts_code":"600001.SH","trade_date":"20200102","up_limit":11,"down_limit":9}')`)
	const day = "2020-01-02"
	raw := []byte("2020-01-02\x00\x00\x00\x02600001\x00\x00\x03\xe8\x00\x00\x03\x20600002\x00\x00\x07\xd0\x00\x00\x03\x20")
	q := &pb.CoverageRequest{Start: day, End: day, DataVersion: "tushare-daily-raw-v1", Codes: []string{"600001", "600002"}}
	read := func() (limitBook, error) { return readLimits(t.Context(), tx, q, false) }
	check := func(a, b string) {
		t.Helper()
		book, err := read()
		if err != nil {
			t.Fatal(err)
		}
		if e := mergePack(raw, book, map[string]bool{day: true}, map[string]bool{"600001": true, "600002": true}, day, day); e != nil {
			t.Fatal(e)
		}
		if book[day] == nil || book[day].pair("600001")[0] != priceKey(a) || book[day].pair("600002")[0] != priceKey(b) {
			t.Fatalf("want %q %q got %+v", a, b, book[day])
		}
	}
	check("11", "20")
	run("insert into market_ingest.daily_revision(id,revision_scope,withdrawn) values(2,'partial',true);insert into market_ingest.daily_revision_row values(2,'600001.SH','{}')")
	check("", "20")
	run("insert into market_ingest.daily_revision(id,revision_scope) values(3,'full');insert into market_ingest.daily_revision_row select 3,object_code,payload from market_ingest.daily_revision_row where revision_id=1")
	check("11", "")
	run("insert into market_ingest.daily_revision(id,revision_scope) values(4,'unknown')")
	if _, e := read(); e == nil {
		t.Fatal("unknown revision scope accepted")
	}
}
