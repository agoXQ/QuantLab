package svc

import (
	"database/sql"
	"fmt"
	job "github.com/agoXQ/QuantLab/app/backtest/domain/backtestjob"
	market "github.com/agoXQ/QuantLab/app/market/infrastructure/postgres"
	"os"
	"reflect"
	"testing"
	"time"
)

func TestSupplement(t *testing.T) {
	dsn := os.Getenv("REPLAY_TEST_DSN")
	if dsn == "" {
		t.Skip("dedicated PG required")
	}
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	exec := func(q string) {
		if _, e := db.Exec(q); e != nil {
			t.Fatal(e)
		}
	}
	exec(`
 create schema if not exists market_ingest;
 create table if not exists market_ingest.daily_revision(id bigint,source text,dataset text,trade_date date,visible_at timestamptz,withdrawn boolean);
 insert into market_ingest.daily_revision values (5,'daoshare','suspend_d','2025-01-03',now(),false),(9,'daoshare','index_daily','2025-01-03',now(),false);
 create schema bao_history_v1;
 create table bao_history_v1.listings(symbol text primary key,ipo date);
 create table bao_history_v1.latest(id bigint,symbol text,trade_date date,verdict text,gap boolean,trading boolean,bar jsonb,evidence jsonb,is_index boolean);
 create temp table security(id bigint,stock_code text,exchange text,listing_date date,delisting_date date);
 create temp table trading_calendar(trade_date date,is_open boolean);
 create temp table market_bar(stock_code text,trade_date date,period text,data_version text,open_price numeric,high_price numeric,low_price numeric,close_price numeric,volume bigint,amount numeric,adj_factor numeric);
 insert into trading_calendar select date '2025-01-01'+i,true from generate_series(0,3)i;
 insert into security values(1,'000070','SZSE',null,null);
 insert into bao_history_v1.listings values('sz.000070','2025-01-02');
 insert into market_bar select '000070',trade_date,'day','tushare-daily-raw-v1',8,8,8,8,10,80,null from trading_calendar where trade_date in ('2025-01-02','2025-01-04');
 insert into bao_history_v1.latest values(1,'sz.000070','2025-01-03','HALT_MATCH',true,false,'["8","8","8","8",null,null]','{"previous_close":"8","source":"baostock","adjustflag":"3","reference":{"suspend_d":{"suspend_type":"S"},"revision_ids":{"suspend_d":5}}}',false);
 `)
	j := &job.BacktestJob{DataVersion: "tushare-daily-raw-v1", Universe: []string{"000070"}}
	j.Range.Start = time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)
	j.Range.End = j.Range.Start.AddDate(0, 0, 3)
	j.Config.Adjustment = "none"
	q := Coverage(j)
	legacy, err := market.CheckResearchCoverage(t.Context(), db, q)
	if err != nil || legacy.Missing != 2 {
		t.Fatal(legacy, err)
	}
	scan := func() *market.CoverageDetails {
		c, e := market.CheckVerifiedCoverage(t.Context(), db, q)
		if e != nil {
			t.Fatal(e)
		}
		return c
	}
	c := scan()
	if !c.Ready || c.Suspended != 1 {
		t.Errorf("verified halt missing: %v", c)
	}
	if c.Unlisted != 1 {
		t.Errorf("listing boundary missing: %v", c)
	}
	exec(`create table if not exists market_ingest.daily_revision_row(revision_id bigint,object_code text,payload jsonb);
 insert into market_ingest.daily_revision values(101,'daoshare','stk_limit','2025-01-02',now(),false),(102,'daoshare','stk_limit','2025-01-04',now(),false);
 insert into market_ingest.daily_revision_row values(101,'000070.SZ','{"ts_code":"000070.SZ","trade_date":"20250102","up_limit":8,"down_limit":6}'),(102,'000070.SZ','{"ts_code":"000070.SZ","trade_date":"20250104","up_limit":11,"down_limit":8}')`)
	opening := func() *market.CoverageDetails {
		x, err := market.CheckOpeningCoverage(t.Context(), db, q)
		if err != nil {
			t.Fatal(err)
		}
		return x
	}
	x := opening()
	orig := q.Codes
	for i := 0; i < 1000; i++ {
		q.Codes = append(q.Codes, fmt.Sprintf("9%05d", i))
	}
	wide := opening()
	for i := 0; i < 2; i++ {
		preview, e := market.PreviewCoverage(t.Context(), db, q, false)
		if e != nil || preview.Fingerprint != wide.Fingerprint || !reflect.DeepEqual(preview.SessionsProof, wide.SessionsProof) {
			t.Fatal("cache mismatch", e)
		}
	}
	exec("update market_ingest.daily_revision set withdrawn=true where id=101")
	changed, e := market.PreviewCoverage(t.Context(), db, q, false)
	if e != nil || changed.Fingerprint == wide.Fingerprint {
		t.Fatal("stale on withdrawal", e)
	}
	exec("update market_ingest.daily_revision set withdrawn=false where id=101")
	if !reflect.DeepEqual(wide.SessionsProof.Opening, x.SessionsProof.Opening) {
		t.Fatal("wide/narrow mismatch", wide.SessionsProof.Opening)
	}
	q.Codes = orig
	if x.SessionsProof.Opening == nil {
		t.Error("no opening evidence")
	} else {
		o := x.SessionsProof.Opening
		if o.Up != 1 || o.Down != 1 || o.Checked != 2 || o.Unknown != 0 {
			t.Fatal(o)
		}
		if x.Fingerprint == c.Fingerprint {
			t.Fatal("not frozen")
		}
		exec("update market_ingest.daily_revision set withdrawn=true where id=101")
		y := opening()
		if y.Fingerprint == x.Fingerprint || y.SessionsProof.Opening.Up != 0 || y.SessionsProof.Opening.Unknown != 1 {
			t.Fatal("revision not applied")
		}
		if scan().Fingerprint != c.Fingerprint {
			t.Fatal("legacy changed")
		}
	}
	j.Config.Sessions = c.SessionsProof
	j.Config.CoverageDigest = c.Fingerprint
	j.Config.WarmupStart = c.WarmupStart
	if ok, e := VerifyFrozenCoverage(t.Context(), db, j); !ok || e != nil {
		t.Error("same proof", e)
	}
	exec("update bao_history_v1.latest set verdict='CONFLICT'")
	if ok, _ := VerifyFrozenCoverage(t.Context(), db, j); ok {
		t.Error("changed accepted")
	}
	if scan().Reason != "PRICE_GAP" {
		t.Error("conflict")
	}
	exec("update bao_history_v1.latest set verdict='HALT_MATCH'")
	exec(`insert into bao_history_v1.latest values(7,'sh.000300','2025-01-03','INDEX_MATCH',false,null,'["1","3","1","2"]','{"reference":{"revision_ids":{"index_daily":9},"index_daily":{"close":2}}}',true)`)
	load := func() float64 {
		quotes := map[string]float64{"2025-01-03": 0, "2025-01-04": 0}
		ex := map[string]string{"2025-01-03": "NOT_PUBLISHED", "2025-01-04": "MARKET_CLOSED"}
		_, e := reconstructIndex(t.Context(), db, 10, "000300.SH", quotes, ex)
		if e != nil || quotes["2025-01-04"] != 0 {
			t.Fatal(e)
		}
		return quotes["2025-01-03"]
	}
	if load() != 2 {
		t.Error("missing verified index")
	}
	exec("update market_ingest.daily_revision set withdrawn=true where id=9")
	if load() != 0 {
		t.Fatal("withdrawn reference accepted")
	}
	exec("update market_ingest.daily_revision set withdrawn=false where id=9")
	exec("update bao_history_v1.latest set verdict='INDEX_OBSERVED' where is_index")
	if load() != 0 {
		t.Error("single source accepted")
	}
	q.Required = append(q.Required, "adjustment")
	if scan().Ready {
		t.Error("no factor")
	}
}

// An input signed before three-venue coverage has neither VenueVersion nor
// the retrospective BJ listing. A later market upgrade must not rewrite it.
func TestFrozenLegacyVenue(t *testing.T) {
	dsn := os.Getenv("QL_TEST_PG")
	if dsn == "" {
		t.Skip("requires a fresh PG")
	}
	db, e := sql.Open("postgres", dsn)
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	_, e = db.Exec(`create schema market_ingest;
 create table market_ingest.daily_revision(id bigint,source text,dataset text,trade_date date,visible_at timestamptz,withdrawn boolean);
 create table market_ingest.daily_revision_row(revision_id bigint,object_code text,payload jsonb);
 insert into market_ingest.daily_revision values(1,'daoshare','stk_limit','2025-01-03',now(),false);
 insert into market_ingest.daily_revision_row values(1,'920001.BJ','{"ts_code":"920001.BJ","trade_date":"20250103","up_limit":12,"down_limit":8}');
 create temp table security(id bigint,stock_code text,exchange text,asset_type text,listing_date date,delisting_date date);
 create temp table trading_calendar(trade_date date,is_open boolean);
 create temp table market_bar(stock_code text,trade_date date,period text,data_version text,open_price numeric,high_price numeric,low_price numeric,close_price numeric,volume bigint,amount numeric,adj_factor numeric);
 insert into security values(1,'920001','BSE','STOCK',null,null);
 insert into trading_calendar values('2025-01-03',true);
 insert into market_bar values('920001','2025-01-03','day','tushare-daily-raw-v1',10,10,10,10,100,1000,1)`)
	if e != nil {
		t.Fatal(e)
	}
	defer db.Exec("drop schema market_ingest cascade")
	j := &job.BacktestJob{DataVersion: "tushare-daily-raw-v1", Universe: []string{"920001"}}
	j.Range.Start = time.Date(2025, 1, 3, 0, 0, 0, 0, time.UTC)
	j.Range.End = j.Range.Start
	j.Config.Adjustment = "none"
	c, e := market.CheckOpeningCoverage(market.WithFrozenVenues(t.Context(), nil), db, Coverage(j))
	if e != nil {
		t.Fatal(e)
	}
	if c.SessionsProof.Opening.Unknown != 1 {
		t.Fatal("legacy sample unexpectedly matched BJ")
	}
	j.Config.Sessions = c.SessionsProof
	j.Config.CoverageDigest = c.Fingerprint
	j.Config.WarmupStart = c.WarmupStart
	if ok, e := VerifyFrozenCoverage(t.Context(), db, j); e != nil || !ok {
		t.Fatal("legacy frozen coverage invalidated", e)
	}
}
