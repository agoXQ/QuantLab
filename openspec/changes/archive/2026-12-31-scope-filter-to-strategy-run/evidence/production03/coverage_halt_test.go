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
 create table market_bar as select '688005' stock_code,trade_date,'day' period,'tushare-daily-raw-v1' data_version,37.35 open_price,37.35 high_price,37.35 low_price,case when trade_date='2026-01-19' then 33.18 else 37.35 end close_price,1000 volume,37350 amount,1 adj_factor from trading_calendar where is_open and trade_date not between '2026-01-14' and '2026-01-16';
 create table market_ingest.daily_revision as select i id,'daoshare' source,'suspend_d' dataset,date '2026-01-01'+i-1 trade_date,now()-interval '1 day' visible_at,false withdrawn from generate_series(14,16)i;
 create table market_ingest.batch as select source,trade_date,dataset,'complete' status from market_ingest.daily_revision;
 create table market_ingest.stock_suspension as select source,trade_date,'688005.SH' ts_code,'S' suspend_type,'' suspend_timing from market_ingest.daily_revision;
 create table bao_history_v1.latest as select id,'sh.688005' symbol,trade_date,'HALT_MATCH' verdict,true gap,false trading,'[37.35,37.35,37.35,37.35]'::jsonb bar,
 jsonb_build_object('source','baostock','adjustflag','3','previous_close',37.35,'reference',jsonb_build_object('revision_ids',jsonb_build_object('suspend_d',id),'suspend_d',jsonb_build_object('suspend_type','S','suspend_timing',case when id=16 then '09:30-09:30' else '' end))) evidence,false is_index from market_ingest.daily_revision`)
	exec(`insert into market_ingest.stock_suspension values ('daoshare','2026-01-15','688005.SH','R','');
 update market_ingest.daily_revision set id=case id when 14 then 5513 when 15 then 5514 else 31499 end;
 insert into market_ingest.daily_revision values (5515,'daoshare','suspend_d','2026-01-16',now()-interval '2 days',false);
 update bao_history_v1.latest set evidence=jsonb_set(jsonb_set(evidence,'{reference,suspend_d,suspend_timing}','""'),'{reference,revision_ids,suspend_d}',to_jsonb(case id when 14 then 5513 when 15 then 5514 else 31499 end));
 create table proposed as table bao_history_v1.latest;
 truncate bao_history_v1.latest`)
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
	scan(false)
	for _, i := range []int{16, 14, 15} {
		exec(fmt.Sprintf("insert into bao_history_v1.latest select * from proposed where id=%d", i))
		scan(i == 15)
	}
	exec("update market_ingest.daily_revision set withdrawn=true where id=31499")
	scan(false)
}
