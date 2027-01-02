package svc

import (
	"database/sql"
	"fmt"
	"github.com/agoXQ/QuantLab/app/backtest/application/forward"
	job "github.com/agoXQ/QuantLab/app/backtest/domain/backtestjob"
	"github.com/agoXQ/QuantLab/app/backtest/domain/valueobject"
	"github.com/agoXQ/QuantLab/app/backtest/infrastructure/frozen"
	"github.com/agoXQ/QuantLab/app/backtest/migrations"
	market "github.com/agoXQ/QuantLab/app/market/infrastructure/postgres"
	"github.com/agoXQ/QuantLab/pkg/replaydata"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"
)

func TestRunFilterPlan(t *testing.T) {
	t.Setenv("FORWARD_ENABLED", "true")
	t.Setenv("FORWARD_WORKER_ENABLED", "false")
	t.Setenv("FORWARD_RPC_SECRET", "01234567890123456789012345678901")
	sc := &ServiceContext{DB: &sql.DB{}, MarketDataDB: &sql.DB{}, StrategyResolver: &versionFixture{}}
	sc.startForward(nil, nil)
	for _, tc := range []struct {
		f    string
		bars int
	}{
		{"INDEX_CLOSE('000300')>MA(INDEX_CLOSE('000300'),60)", 60},
		{"INDEX_CLOSE('000300')>SECURITY('600001.SH',CLOSE)", 1},
		{"FILTER(C>MA(C,250),5)", 250},
		{"FILTER(REF(C,1)>10,0)", 2},
		{"FILTER(C>O,2) AND PERCENT_RANK(C)>0.5", 1},
		{"FILTER(INDEX_CLOSE('000300')>0,2)", 1},
	} {
		j := &job.BacktestJob{FormulaProfile: "tdx_daily_v1", Formula: tc.f, Config: job.DefaultConfig()}
		if err := sc.Forward.Prepare(t.Context(), j); err != nil || j.Config.LookbackBars != tc.bars {
			t.Errorf("%s plan: %v bars %d want %d", tc.f, err, j.Config.LookbackBars, tc.bars)
		}
	}
	for _, rule := range []string{"REFX(C,1)>0", "FILTER(C>0,-1)", "FILTER(C>0,1.5)"} {
		j := &job.BacktestJob{FormulaProfile: "tdx_daily_v1", Formula: "C>0", Config: job.DefaultConfig()}
		j.Config.SellRule = rule
		if e := sc.Forward.Prepare(t.Context(), j); e == nil || !strings.Contains(fmt.Sprint(e), "卖出") {
			t.Errorf("%s missing field diagnosis: %v", rule, e)
		}
	}
}

func TestFilterWindow(t *testing.T) {
	db := phaseDB(t)
	ctx := t.Context()
	// Coverage owns the transaction, so use temp relations on one connection.
	defer db.Exec("drop table if exists pg_temp.market_bar,pg_temp.security,pg_temp.trading_calendar")
	exec := func(s string) {
		t.Helper()
		if _, err := db.ExecContext(ctx, s); err != nil {
			t.Fatal(err)
		}
	}
	exec(`create temp table trading_calendar(trade_date date,is_open bool);
 create temp table security(id bigint, stock_code text,listing_date date,delisting_date date,exchange text,asset_type text);
 create temp table market_bar(stock_code text,trade_date date,period text,data_version text,open_price numeric,close_price numeric,high_price numeric,low_price numeric,volume bigint,amount numeric,adj_factor numeric);
 insert into trading_calendar select date '2026-12-25'-i,true from generate_series(0,249)i;
 insert into security values(1,'600001','2000-01-01',null,'SSE','STOCK');
 insert into market_bar select '600001',trade_date,'day','prices',10,11,12,9,1000,10000,1 from trading_calendar`)
	j := phaseJob("FILTER(C>MA(C,250),5)", "prices", "", "2026-12-25")
	j.Config = job.DefaultConfig()
	j.Universe = []string{"600001"}

	r, why, e := PrepareSnapshot(ctx, db, j, "none")
	if e != nil || why != "" || !r.Ready || j.Config.LookbackBars != 250 || Coverage(j).Warmup != 249 || j.Config.FilterStart != j.Range.Start.Format(time.DateOnly) {
		t.Fatal("plan", why, e, r)
	}
	check := func(want bool) {
		t.Helper()
		c, e := market.CheckResearchCoverage(ctx, db, Coverage(j))
		if e != nil || c.Ready != want {
			t.Fatalf("coverage %+v %v", c, e)
		}
	}
	check(true)
	exec("delete from market_bar where trade_date='2026-12-01'")
	check(false)
	j.Formula += " AND EMA(C,5)>0"
	_, history, why := executionRequirements(ctx, j, "none")
	if !history || why != "" {
		t.Fatal("independent history lost", why)
	}
}

func TestDirectFrozenFilter(t *testing.T) {
	testExchange(t, "C>10", true, func(db *sql.DB, _ *forward.Service) {
		if _, err := db.Exec(migrations.Schema()); err != nil {
			t.Fatal(err)
		}
		_, err := db.Exec(`alter table security add column id bigint default 1,add column backtest_excluded boolean default false;
 insert into security(stock_code,exchange,asset_type,id,backtest_excluded) values('000792','SZSE','STOCK',2,true);
 update market_bar set data_version='tushare-daily-raw-v1';
 insert into market_ingest.daily_revision select 1000+id,source,'stk_limit',trade_date,visible_at,false,'full' from market_ingest.daily_revision;
 insert into market_ingest.daily_revision_row select id,'600001.SH',jsonb_build_object('ts_code','600001.SH','trade_date',to_char(trade_date,'YYYYMMDD'),'up_limit',12,'down_limit',9) from market_ingest.daily_revision where dataset='stk_limit'`)
		if err != nil {
			t.Fatal(err)
		}
		j := phaseJob("FILTER(INDEX_CLOSE('000300')>C,2)", "tushare-daily-raw-v1", "", "2026-12-21")
		if err := db.QueryRow("select max(id)::text from market_ingest.daily_revision").Scan(&j.DailySnapshotID); err != nil {
			t.Fatal(err)
		}
		j.UserID = 7
		j.InitialCapital = 100000
		j.Universe = []string{"000792", "600001"}
		j.Range.Start = j.Range.End.AddDate(0, 0, -2)
		j.Config = job.DefaultConfig()
		j.Config.SettlementVersion = "cash_v1"
		j.Status = valueobject.JobStatusCreated
		j.CreatedAt = time.Now()
		creator := verifiedCreator(db, db, "none", nil)
		if err = creator(t.Context(), j); err != nil {
			t.Fatal(err)
		}
		if len(j.Universe) != 1 || j.Universe[0] != "600001" {
			t.Fatal("direct creation retained excluded stock")
		}
		if proof := j.Config.Sessions; proof == nil || proof.VenueVersion != 0 || proof.Opening == nil || proof.Opening.Effective != nil {
			t.Fatal("direct strict job used research-only evidence")
		}
		if j.Config.FilterStart != "2026-12-21" || j.Config.SnapshotID == "" || j.ID == 0 {
			t.Fatal("missing direct evidence")
		}
		if err = (frozen.Store{DB: db}).Verify(t.Context(), j); err != nil {
			t.Fatal(err)
		}
		if _, err = db.Exec("update market_ingest.daily_revision set withdrawn=true where dataset='index_daily' and trade_date='2026-12-21'"); err != nil {
			t.Fatal(err)
		}
		if err = (frozen.Store{DB: db}).Verify(t.Context(), j); err != nil {
			t.Fatal("frozen input mutated", err)
		}
		j.ID = 0
		j.Config = job.DefaultConfig()
		if err = creator(t.Context(), j); err == nil || !strings.Contains(err.Error(), "000300.SH") || !strings.Contains(err.Error(), "2026-12-21") || j.ID != 0 {
			t.Fatal("missing reference was not located", err)
		}
		if _, err = db.Exec("update market_ingest.daily_revision set withdrawn=false;update market_bar set data_version='fixture-daily'"); err != nil {
			t.Fatal(err)
		}
	})
}

// The supplement must refer to the new revision before coverage can recover.
func TestCorrectedHalt(t *testing.T) {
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
 create table security as select 1 id,'688005' stock_code,'SSE' exchange,'STOCK' asset_type,date '2019-07-22' listing_date,null::date delisting_date;
 create table bao_history_v1.listings(symbol text,ipo date);
 create table trading_calendar as select d::date trade_date,extract(isodow from d)<6 is_open from generate_series(date '2025-12-01',date '2026-12-25',interval '1 day') d;
 create table market_bar as select '688005' stock_code,trade_date,'day' period,'tushare-daily-raw-v1' data_version,37.35 open_price,37.35 high_price,37.35 low_price,37.35 close_price,1000 volume,37350 amount,1 adj_factor from trading_calendar where is_open and trade_date not between '2026-01-14' and '2026-01-16';
 create table market_ingest.daily_revision as select i id,'daoshare' source,'suspend_d' dataset,date '2026-01-01'+i-1 trade_date,now()-interval '1 day' visible_at,false withdrawn from generate_series(14,16)i;
 create table market_ingest.batch as select source,trade_date,dataset,'complete' status from market_ingest.daily_revision;
 create table market_ingest.stock_suspension as select source,trade_date,'688005.SH' ts_code,'S' suspend_type,'' suspend_timing from market_ingest.daily_revision;
 create table bao_history_v1.latest as select id,'sh.688005' symbol,trade_date,'HALT_MATCH' verdict,true gap,false trading,'[37.35,37.35,37.35,37.35]'::jsonb bar,
 jsonb_build_object('source','baostock','adjustflag','3','previous_close',37.35,'reference',jsonb_build_object('revision_ids',jsonb_build_object('suspend_d',id),'suspend_d',jsonb_build_object('suspend_type','S','suspend_timing',case when id=16 then '09:30-09:30' else '' end))) evidence,false is_index from market_ingest.daily_revision`)
	j := phaseJob("FILTER(C>=MA(C,250),2)", "tushare-daily-raw-v1", "", "2026-12-25")
	j.Universe = []string{"688005"}
	if _, why, e := PrepareSnapshot(t.Context(), db, j, "none"); e != nil || why != "" {
		t.Fatal(why, e)
	}
	scan := func(want bool) *replaydata.Sessions {
		c, e := market.CheckVerifiedCoverage(t.Context(), db, Coverage(j))
		if e != nil || c.Ready != want {
			t.Fatalf("coverage want=%t got=%+v err=%v", want, c, e)
		}
		return c.SessionsProof
	}
	if q := Coverage(j); q.Warmup != 252 {
		t.Fatalf("MA250 needs 249 live bars before D1, plus three halts, got %d", q.Warmup)
	}
	old := scan(false)
	exec("insert into market_ingest.daily_revision values(17,'daoshare','suspend_d','2026-01-16',now(),false)")
	scan(false)
	exec(`update bao_history_v1.latest set id=17,evidence=jsonb_set(jsonb_set(evidence,'{reference,suspend_d,suspend_timing}','""'),'{reference,revision_ids,suspend_d}','17') where id=16`)
	now := scan(true)
	if old.Halts["688005"]["2026-01-16"].ID != 0 || now.Halts["688005"]["2026-01-16"].Close != 37.35 {
		t.Fatal("unverified halt or bad valuation")
	}
	exec("update market_ingest.daily_revision set withdrawn=true where id=17")
	scan(false)
}

func TestFilterResultWindows(t *testing.T) {
	for f, n := range map[string]int{"FILTER(C>MA(C,250),2)": 1, "REF(FILTER(C>0,2),1)>0": 2, "X:=FILTER(C>0,2);COUNT(X,5)>0": 5} {
		j := &job.BacktestJob{FormulaProfile: "tdx_daily_v1", Formula: f}
		r, why := PrepareResearch(t.Context(), j, "none")
		if why != "" || r.FilterBars != n || j.Config.FilterBars != n {
			t.Fatal(f, r, why)
		}
	}
}
