package svc

import (
	"database/sql"
	"os"
	"testing"
	"time"

	job "github.com/agoXQ/QuantLab/app/backtest/domain/backtestjob"
	market "github.com/agoXQ/QuantLab/app/market/infrastructure/postgres"
)

func TestVerifiedHistorySQL(t *testing.T) {
	dsn := os.Getenv("REPLAY_TEST_DSN")
	if dsn == "" {
		t.Skip("requires a fresh disposable database without market_ingest")
	}
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	execute := func(sql string) {
		if _, err := db.ExecContext(t.Context(), sql); err != nil {
			t.Fatal(err)
		}
	}
	// Coverage opens its own repeatable-read transaction. Use a disposable
	// database, reject existing schemas and let the test container own teardown.
	// Avoid BEGIN on the pinned session, which conflicts with database/sql.

	execute(`
 CREATE SCHEMA market_ingest;
 CREATE TABLE market_ingest.daily_revision(id bigint,source text,dataset text,trade_date date,visible_at timestamptz,withdrawn boolean,revision_scope text default 'full');
 CREATE TABLE market_ingest.daily_revision_row(revision_id bigint,object_code text,payload jsonb);
 CREATE TEMP TABLE security(id bigint,stock_code text,listing_date date,delisting_date date,exchange text,asset_type text);
 CREATE TEMP TABLE trading_calendar(trade_date date,is_open bool);
 CREATE TEMP TABLE market_bar(stock_code text,trade_date date,period text,data_version text,open_price numeric,close_price numeric,high_price numeric,low_price numeric,volume bigint,amount numeric,adj_factor numeric);
 INSERT INTO security VALUES(1,'000300','2025-01-01',NULL,'SZSE','STOCK');
 INSERT INTO trading_calendar SELECT date '2025-01-01'+i,true FROM generate_series(0,11)i;
 INSERT INTO market_bar SELECT '000300',trade_date,'day','prices','100',101,102,99,100,10000,1 FROM trading_calendar;
 INSERT INTO market_ingest.daily_revision SELECT i+1,'daoshare','index_daily',date '2025-01-01'+i,(date '2025-01-01'+i+time '14:59') AT TIME ZONE 'Asia/Shanghai',false FROM generate_series(0,11)i;
 INSERT INTO market_ingest.daily_revision_row SELECT id,'000300.SH',jsonb_build_object('close',100+id) FROM market_ingest.daily_revision;
 `)
	j := &job.BacktestJob{FormulaProfile: "tdx_daily_v1", Formula: "FILTER(CLOSE>OPEN,3)", DataVersion: "prices", DailySnapshotID: "12", Universe: []string{"000300"}}
	j.Range.Start = time.Date(2025, 1, 11, 0, 0, 0, 0, time.UTC)
	j.Range.End = j.Range.Start.AddDate(0, 0, 1)
	run := func(want string) {
		t.Helper()
		r, reason, err := legacySnapshot(t.Context(), db, j, "none")
		if err != nil || reason != want || r.Ready != (want == "") {
			t.Fatalf("%s: %+v %s %v", j.Formula, r, reason, err)
		}
	}
	run("")
	cov, err := market.CheckResearchCoverage(t.Context(), db, Coverage(j))
	if err != nil || !cov.Ready || cov.WarmupStart != "2025-01-01" {
		t.Fatalf("%+v %v", cov, err)
	}
	missing := *j
	missing.Formula = "RANK(ROUND2(C,2))>0"
	missing.Config = job.Config{}
	missing.Universe = []string{"000300", "000999"}
	if _, why := PrepareResearch(t.Context(), &missing, "none"); why != "" {
		t.Fatal(why)
	}
	if v, err := market.CheckResearchCoverage(t.Context(), db, Coverage(&missing)); err != nil || v.Ready {
		t.Fatalf("incomplete pool: %+v %v", v, err)
	}
	execute("update market_bar set close_price=100 where trade_date='2025-01-02'")
	next, err := market.CheckResearchCoverage(t.Context(), db, Coverage(j))
	if err != nil || next.Fingerprint == cov.Fingerprint {
		t.Fatalf("history revision not detected: %+v %v", next, err)
	}
	execute("update security set listing_date=null")
	run("DEPENDENCY_UNVERIFIED")
	execute(`create table market_ingest.security_reference(source text,dataset text,ts_code text,list_date date);
 insert into market_ingest.security_reference values
 ('daoshare','stock_basic','000300.SH','2025-01-03'),
 ('daoshare','etf_basic','000300.SZ','2025-01-04'),
 ('other','stock_basic','000300.SZ','2025-01-05')`)
	run("DEPENDENCY_UNVERIFIED")
	execute(`create schema bao_history_v1; create table bao_history_v1.listings(symbol text,ipo date);
 insert into bao_history_v1.listings values ('sz.000300','2025-01-03')`)
	run("")
	if j.Config.ReplayData.HistoryStart["000300"] != "2025-01-03" {
		t.Fatal("missing qualified IPO fallback")
	}
	execute(`update security set listing_date='2025-01-02';
 insert into market_ingest.security_reference values ('daoshare','stock_basic','000300.SZ','2025-01-01'),('daoshare','stock_basic','000300.SZ','2025-01-01')`)
	run("")
	if j.Config.ReplayData.HistoryStart["000300"] != "2025-01-01" {
		t.Fatal("stock_basic must take precedence")
	}
	execute("insert into market_ingest.security_reference values ('daoshare','stock_basic','000300.SZ','2025-01-02')")
	run("DEPENDENCY_UNVERIFIED")
	execute("update market_ingest.security_reference set list_date='2025-01-13'")
	run("DEPENDENCY_UNVERIFIED")
	execute("drop schema bao_history_v1 cascade; update security set listing_date=null; update market_ingest.security_reference set list_date='2025-01-01'; update market_bar set volume=0 where trade_date='2025-01-01'")
	run("DEPENDENCY_UNVERIFIED")
	execute("update market_bar set volume=100 where trade_date='2025-01-01'")
	j.Config = job.Config{}
	j.Formula = "INDEX_CLOSE('000300')>0"
	run("")
	if got := j.Config.ReplayData.References["index:000300.SH"]["2025-01-11"]; got != 111 {
		t.Fatal(got)
	}
	cov, err = market.CheckResearchCoverage(t.Context(), db, Coverage(j))
	if err != nil || !cov.Ready {
		t.Fatalf("index coverage: %+v %v", cov, err)
	}
	j.Config.CoverageDigest = cov.Fingerprint
	j.Config.WarmupStart = cov.WarmupStart
	if err := VerifyCoverage(db, "none")(t.Context(), j); err != nil {
		t.Fatal(err)
	}
	execute("update market_ingest.daily_revision set visible_at=visible_at+interval '2 minutes' where id=11")
	if err := VerifyCoverage(db, "none")(t.Context(), j); err == nil {
		t.Error("stale reference snapshot accepted")
	}
	run("")
	if j.Config.ReplayData.References["index:000300.SH"]["2025-01-11"] != 0 {
		t.Error("not yet published must suppress the signal")
	}
	execute("update market_ingest.daily_revision set visible_at=visible_at+interval '2 minutes' where id=12")
	run("REFERENCE_GAP")
	execute("update market_ingest.daily_revision set visible_at=visible_at-interval '2 minutes' where id=12")
	execute("delete from market_ingest.daily_revision_row where revision_id=11")
	run("REFERENCE_GAP")
	execute("create schema if not exists bao_history_v1; create table bao_history_v1.hs300_pair(id bigint,trade_date date,is_open bool,bao numeric,sina numeric); insert into bao_history_v1.hs300_pair values(1,'2025-01-11',true,123,123.001)")
	j.Config.ResearchIndex = true
	run("REFERENCE_GAP") // never mask a damaged existing revision
	execute("delete from market_ingest.daily_revision where id<=11; insert into bao_history_v1.hs300_pair select i+1,date '2025-01-11'-i,true,123,123 from generate_series(1,10)i")
	run("")
	if j.Config.ReplayData.IndexEvidence["index:000300.SH"]["2025-01-11"] != -1 {
		t.Fatal("no paired history")
	}
	execute("update bao_history_v1.hs300_pair set sina=124")
	run("REFERENCE_GAP")
	j.Config.ResearchIndex = false
	execute("drop table bao_history_v1.hs300_pair; drop schema bao_history_v1; insert into market_ingest.daily_revision select i+1,'daoshare','index_daily',date '2025-01-01'+i,(date '2025-01-01'+i+time '14:59') AT TIME ZONE 'Asia/Shanghai',false from generate_series(0,10)i")
	execute("insert into market_ingest.daily_revision values(13,'daoshare','trade_cal','2025-01-11','2025-01-10 12:00:00+08',false); insert into market_ingest.daily_revision_row values(13,'SSE','{\"is_open\":false}')")
	j.DailySnapshotID = "13"
	run("")
	j.Config = job.Config{}
	execute("update security set listing_date=null")
	j.Formula = "SECURITY('000300.SZ',CLOSE)>0"
	run("")
	if got := j.Config.ReplayData.References["equity:000300.SZ"]["2025-01-11"]; got != 101 {
		t.Fatal(got)
	}
	execute("update market_bar set volume=0 where trade_date='2025-01-11'")
	run("")
	if j.Config.ReplayData.References["equity:000300.SZ"]["2025-01-11"] != 0 {
		t.Error("zero-volume session not excluded")
	}
	j.Formula = "INDEX_CLOSE('000300')>SECURITY('000300.SZ',CLOSE)"
	run("")
	execute("update market_bar set volume=case when trade_date='2025-01-12' then 0 else 100 end")
	run("REFERENCE_GAP")
	execute("update market_bar set volume=case when trade_date='2025-01-11' then 0 else 100 end")
	j.Formula = "REF(SECURITY('000300.SZ',CLOSE),11)>0"
	run("REFERENCE_WARMUP_GAP")
	j.Formula = "SECURITY('000300.SH',CLOSE)>0"
	run("REFERENCE_GAP")
}
