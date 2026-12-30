package svc

import (
	"database/sql"
	"fmt"
	market "github.com/agoXQ/QuantLab/app/market/infrastructure/postgres"
	"github.com/agoXQ/QuantLab/pkg/replaydata"
	"net/url"
	"os"
	"testing"
	"time"
)

func TestActualHaltWindow(t *testing.T) {
	dsn := os.Getenv("FORWARD_TEST_DSN")
	if dsn == "" {
		t.Skip("disposable database required")
	}
	u, e := url.Parse(dsn)
	if e != nil || u.Hostname() != "127.0.0.1" {
		t.Fatal("loopback required")
	}
	admin, e := sql.Open("postgres", dsn)
	if e != nil {
		t.Fatal(e)
	}
	defer admin.Close()
	name := fmt.Sprintf("halt_%d", time.Now().UnixNano())
	if _, e = admin.Exec("create database " + name); e != nil {
		t.Fatal(e)
	}
	defer admin.Exec("drop database " + name)
	u.Path = "/" + name
	db, e := sql.Open("postgres", u.String())
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	exec := func(sql string) {
		t.Helper()
		if _, e := db.Exec(sql); e != nil {
			t.Fatal(e)
		}
	}
	exec(`create schema market_ingest;create schema bao_history_v1;
 create table security as select 1 id,'688005' stock_code,'SSE' exchange,'STOCK' asset_type,null::date listing_date,null::date delisting_date;
 create table bao_history_v1.listings(symbol text,ipo date);
 create table trading_calendar as select d::date trade_date, to_char(d,'YYYY-MM-DD') in (select jsonb_array_elements_text('["2025-12-11", "2025-12-12", "2025-12-15", "2025-12-16", "2025-12-17", "2025-12-18", "2025-12-19", "2025-12-22", "2025-12-23", "2025-12-24", "2025-12-25", "2025-12-26", "2025-12-29", "2025-12-30", "2025-12-31", "2026-01-05", "2026-01-06", "2026-01-07", "2026-01-08", "2026-01-09", "2026-01-12", "2026-01-13", "2026-01-14", "2026-01-15", "2026-01-16", "2026-01-19", "2026-01-20", "2026-01-21", "2026-01-22", "2026-01-23", "2026-01-26", "2026-01-27", "2026-01-28", "2026-01-29", "2026-01-30", "2026-02-02", "2026-02-03", "2026-02-04", "2026-02-05", "2026-02-06", "2026-02-09", "2026-02-10", "2026-02-11", "2026-02-12", "2026-02-13", "2026-02-24", "2026-02-25", "2026-02-26", "2026-02-27", "2026-03-02", "2026-03-03", "2026-03-04", "2026-03-05", "2026-03-06", "2026-03-09", "2026-03-10", "2026-03-11", "2026-03-12", "2026-03-13", "2026-03-16", "2026-03-17", "2026-03-18", "2026-03-19", "2026-03-20", "2026-03-23", "2026-03-24", "2026-03-25", "2026-03-26", "2026-03-27", "2026-03-30", "2026-03-31", "2026-04-01", "2026-04-02", "2026-04-03", "2026-04-07", "2026-04-08", "2026-04-09", "2026-04-10", "2026-04-13", "2026-04-14", "2026-04-15", "2026-04-16", "2026-04-17", "2026-04-20", "2026-04-21", "2026-04-22", "2026-04-23", "2026-04-24", "2026-04-27", "2026-04-28", "2026-04-29", "2026-04-30", "2026-05-06", "2026-05-07", "2026-05-08", "2026-05-11", "2026-05-12", "2026-05-13", "2026-05-14", "2026-05-15", "2026-05-18", "2026-05-19", "2026-05-20", "2026-05-21", "2026-05-22", "2026-05-25", "2026-05-26", "2026-05-27", "2026-05-28", "2026-05-29", "2026-06-01", "2026-06-02", "2026-06-03", "2026-06-04", "2026-06-05", "2026-06-08", "2026-06-09", "2026-06-10", "2026-06-11", "2026-06-12", "2026-06-15", "2026-06-16", "2026-06-17", "2026-06-18", "2026-06-22", "2026-06-23", "2026-06-24", "2026-06-25", "2026-06-26", "2026-06-29", "2026-06-30", "2026-07-01", "2026-07-02", "2026-07-03", "2026-07-06", "2026-07-07", "2026-07-08", "2026-07-09", "2026-07-10", "2026-07-13", "2026-07-14", "2026-07-15", "2026-07-16", "2026-07-17", "2026-07-20", "2026-07-21", "2026-07-22", "2026-07-23", "2026-07-24", "2026-07-27", "2026-07-28", "2026-07-29", "2026-07-30", "2026-07-31", "2026-08-03", "2026-08-04", "2026-08-05", "2026-08-06", "2026-08-07", "2026-08-10", "2026-08-11", "2026-08-12", "2026-08-13", "2026-08-14", "2026-08-17", "2026-08-18", "2026-08-19", "2026-08-20", "2026-08-21", "2026-08-24", "2026-08-25", "2026-08-26", "2026-08-27", "2026-08-28", "2026-08-31", "2026-09-01", "2026-09-02", "2026-09-03", "2026-09-04", "2026-09-07", "2026-09-08", "2026-09-09", "2026-09-10", "2026-09-11", "2026-09-14", "2026-09-15", "2026-09-16", "2026-09-17", "2026-09-18", "2026-09-21", "2026-09-22", "2026-09-23", "2026-09-24", "2026-09-28", "2026-09-29", "2026-09-30", "2026-10-08", "2026-10-09", "2026-10-12", "2026-10-13", "2026-10-14", "2026-10-15", "2026-10-16", "2026-10-19", "2026-10-20", "2026-10-21", "2026-10-22", "2026-10-23", "2026-10-26", "2026-10-27", "2026-10-28", "2026-10-29", "2026-10-30", "2026-11-02", "2026-11-03", "2026-11-04", "2026-11-05", "2026-11-06", "2026-11-09", "2026-11-10", "2026-11-11", "2026-11-12", "2026-11-13", "2026-11-16", "2026-11-17", "2026-11-18", "2026-11-19", "2026-11-20", "2026-11-23", "2026-11-24", "2026-11-25", "2026-11-26", "2026-11-27", "2026-11-30", "2026-12-01", "2026-12-02", "2026-12-03", "2026-12-04", "2026-12-07", "2026-12-08", "2026-12-09", "2026-12-10", "2026-12-11", "2026-12-14", "2026-12-15", "2026-12-16", "2026-12-17", "2026-12-18", "2026-12-21", "2026-12-22", "2026-12-23", "2026-12-24", "2026-12-25"]'::jsonb)) is_open from generate_series(date '2025-12-11',date '2026-12-25',interval '1 day') d;
 create table market_bar(stock_code text, trade_date date,period text,data_version text,open_price numeric,high_price numeric,low_price numeric,close_price numeric,volume numeric,amount numeric,adj_factor numeric);
 create table market_ingest.daily_revision(id bigint,source text,dataset text,trade_date date,visible_at timestamptz,withdrawn bool);
 create table market_ingest.batch(source text,trade_date date,dataset text,status text);
 create table market_ingest.stock_suspension(source text,trade_date date,ts_code text,suspend_type text,suspend_timing text);
 create table bao_history_v1.latest(id bigint,symbol text,trade_date date,verdict text,gap bool,trading bool,bar jsonb,evidence jsonb,is_index bool)`)
	raw := os.Getenv("QL_BAR_SAMPLE")
	for _, table := range []string{"market_bar", "market_ingest.daily_revision", "market_ingest.batch", "market_ingest.stock_suspension", "bao_history_v1.latest"} {
		if _, err := db.Exec("insert into "+table+" select * from jsonb_populate_recordset(NULL::"+table+",($1::jsonb)->($2::text))", raw, table); err != nil {
			t.Fatal(err)
		}
	}
	var n int
	if err := db.QueryRow("select count(*) from market_bar").Scan(&n); err != nil || n != 250 {
		t.Fatal(n, err)
	}
	j := phaseJob("FILTER(C>=MA(C,250),2)", "tushare-daily-raw-v1", "", "2026-12-25")
	j.Universe = []string{"688005"}
	if _, why, e := PrepareSnapshot(t.Context(), db, j, "none"); e != nil || why != "" {
		t.Fatal(why, e)
	}
	scan := func(want bool) *replaydata.Sessions {
		c, e := market.CheckVerifiedCoverage(t.Context(), db, Coverage(j))
		if e == nil {
			t.Logf("ready=%v missing=%d examples=%v", c.Ready, c.Missing, c.Examples)
		}
		if e != nil || c.Ready != want {
			t.Fatalf("coverage want=%t got=%+v err=%v", want, c, e)
		}
		return c.SessionsProof
	}
	if q := Coverage(j); q.Warmup != 252 {
		t.Fatalf("MA250 needs 249 live bars before D1, plus three halts, got %d", q.Warmup)
	}
	proof := scan(true)
	for _, day := range []string{"2026-01-14", "2026-01-15", "2026-01-16"} {
		h := proof.Halts["688005"][day]
		if h.ID <= 0 || h.Close != 37.35 {
			t.Fatal(day, h)
		}
		t.Log(day, h.ID, h.Close)
	}
	exec("update market_ingest.daily_revision set withdrawn=true where id=31499")
	scan(false)
}
