package svc

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/agoXQ/QuantLab/app/backtest/application/forward"
	job "github.com/agoXQ/QuantLab/app/backtest/domain/backtestjob"
	"github.com/agoXQ/QuantLab/app/backtest/domain/executor"
	"github.com/agoXQ/QuantLab/app/backtest/domain/strategysync"
	"github.com/agoXQ/QuantLab/app/backtest/infrastructure/matching"
	"github.com/agoXQ/QuantLab/app/backtest/infrastructure/strategy"
	"github.com/agoXQ/QuantLab/app/backtest/migrations"
	"github.com/agoXQ/QuantLab/app/formula/infrastructure/dataport"
)

type versionFixture struct{ formula string }

func (v *versionFixture) Resolve(context.Context, int64, int64) (*strategysync.StrategySnapshot, error) {
	return &strategysync.StrategySnapshot{StrategyID: 1, VersionID: 2, AuthorID: 7, VersionNo: "V1", FormulaProfile: "tdx_daily_v1", FormulaText: v.formula}, nil
}

func TestForwardLocalExchange(t *testing.T) { runExchange(t, "C > 10", false) }
func TestForwardFrozenPlan(t *testing.T)    { runExchange(t, "C > 10", true) }
func TestForwardReferenceExchange(t *testing.T) {
	runExchange(t, "C>10 AND INDEX_CLOSE('000300')>SECURITY('600001.SH',CLOSE)", true)
}
func TestForwardHistoryExchange(t *testing.T) { runExchange(t, "C>10 AND FILTER(C>10,3)", true) }
func TestForwardLongWindow(t *testing.T) {
	runExchange(t, "C>MA(C,150)", true)
}

func TestForwardBatchRank(t *testing.T) {
	runExchange(t, "FILTER(C>10,3) AND EMA(C,2)>0 AND RANK(C)=1", true)
}

type boundedExecutor struct{ executor.StrategyExecutor }

func (b boundedExecutor) Execute(ctx context.Context, req executor.Request) (*executor.Result, error) {
	if len(req.Universe) > 64 || len(req.Bars) > 64 {
		return nil, fmt.Errorf("unbounded history %d/%d", len(req.Universe), len(req.Bars))
	}
	return b.StrategyExecutor.Execute(ctx, req)
}

func runExchange(t *testing.T, formula string, check bool) {
	testExchange(t, formula, check, nil)
}

func TestForwardDependencyWindow(t *testing.T) {
	testExchange(t, "C>MA(C,5)", true, func(db *sql.DB, s *forward.Service) {
		ctx := context.Background()
		for _, tc := range []struct {
			f, sell string
			n       int
		}{{"C>10", "", 1}, {"C>MA(C,5)", "", 5}, {"C>MA(C,5)", "C<MA(C,21)", 21}, {"C>MA(C,150)", "", 150}} {
			j := &job.BacktestJob{Formula: tc.f, FormulaProfile: "tdx_daily_v1", Config: job.DefaultConfig()}
			j.Config.SellRule = tc.sell
			if err := s.Prepare(ctx, j); err != nil || j.Config.LookbackBars != tc.n {
				t.Errorf("%s/%s expected %d got %d: %v", tc.f, tc.sell, tc.n, j.Config.LookbackBars, err)
			}
		}
		at := time.Date(2026, 12, 18, 15, 0, 0, 0, time.UTC)
		sqlRun := func(q string) {
			t.Helper()
			if _, err := db.Exec(q); err != nil {
				t.Fatal(err)
			}
		}
		sqlRun(`delete from market_ingest.daily_price where trade_date='2026-12-11';
 insert into market_ingest.daily_price select source,trade_date,dataset,'600002.SH',open,high,low,close,pre_close,vol,amount from market_ingest.daily_price where trade_date='2026-12-18';
 insert into security values('600002','SSE','STOCK',null,'2026-12-18')`)
		if bars, _, err := s.Bars(ctx, at, 5); err != nil || len(bars) != 1 || len(bars["600001"]) != 5 {
			t.Fatal("unrelated gap or new listing blocked window", err)
		}
		sqlRun("update security set listing_date='2026-10-01' where stock_code='600002'")
		var gap forward.MissingInput
		if _, _, err := s.Bars(ctx, at, 5); !errors.As(err, &gap) || !strings.Contains(gap.Dependency, "600002") {
			t.Errorf("in-window gap silently dropped: %v", err)
		}
		sqlRun("delete from security where stock_code='600002';delete from market_ingest.daily_price where ts_code='600002.SH'; update market_ingest.batch set last_success_at=last_success_at+interval '1 minute'")
	})
}

// Keep one tradable, non-signalling stock on the session where 600001
// halts. An entirely unavailable universe has its own wait-state test.
func addTradingPeer(t *testing.T, db *sql.DB) {
	t.Helper()
	if _, err := db.Exec(`insert into security select '600999',exchange,asset_type,delisting_date,listing_date from security where stock_code='600001';
 insert into market_ingest.daily_price select 'daoshare',trade_date,'daily','600999.SH',9,9,9,9,9,10,1 from trading_calendar where is_open;
 insert into market_bar select '600999',trade_date,'day','fixture-daily',9,9,9,1,9,100,1 from trading_calendar where is_open;
 update market_ingest.batch set last_success_at=last_success_at+interval '1 second' where dataset='daily'`); err != nil {
		t.Fatal(err)
	}
}

func testExchange(t *testing.T, formula string, check bool, setup func(*sql.DB, *forward.Service)) {
	withExchange(t, formula, check, setup, true)
}
func withExchange(t *testing.T, formula string, check bool, setup func(*sql.DB, *forward.Service), contest bool) {
	dsn := os.Getenv("FORWARD_TEST_DSN")
	if dsn == "" {
		t.Skip("requires dedicated PostgreSQL")
	}
	u, e := url.Parse(dsn)
	if e != nil || u.Hostname() != "127.0.0.1" {
		t.Fatal("test requires loopback postgres URL")
	}
	admin, e := sql.Open("postgres", dsn)
	if e != nil {
		t.Fatal(e)
	}
	defer admin.Close()
	name := fmt.Sprintf("forward_test_%d", time.Now().UnixNano())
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
	for _, ddl := range []string{migrations.Forward, `create schema market_ingest;
 create table market_ingest.session as select 'daoshare'::text source,d::date trade_date,extract(isodow from d)<6 is_open from generate_series(date '2026-08-01',date '2026-12-31',interval '1 day')d;
 create table market_ingest.batch as select source,trade_date,dataset,'complete'::text status, trade_date+time '15:02' last_success_at from market_ingest.session cross join unnest(array['stk_limit','daily','suspend_d'])dataset where is_open;
 create table market_ingest.daily_price as select source,trade_date,'daily'::text dataset,'600001.SH'::text ts_code,10 open,12 high,9 low,case when trade_date<'2026-12-18' then 9 else 11 end::numeric close,10 pre_close,1000 vol,200 amount from market_ingest.session where is_open;
 create table market_ingest.stock_suspension(source text,ts_code text,trade_date date,suspend_type text,suspend_timing text);
 create table market_ingest.stock_price_limit as select source,trade_date,ts_code,11 up_limit,9 down_limit from market_ingest.daily_price;
 insert into market_ingest.stock_suspension values('daoshare','600001.SH','2026-12-22','S','全天');
 create table data_version as select 'fixture-daily'::text version,now() created_at;
 create table trading_calendar as select trade_date,is_open from market_ingest.session;
 create table security as select '600001' stock_code,'SSE' exchange,'STOCK' asset_type,null::date delisting_date,min(trade_date) listing_date from market_ingest.daily_price;
 create table market_ingest.security_reference as select 'daoshare' source,'stock_basic' dataset,'600001.SH' ts_code,listing_date list_date from security;

 create table market_bar as select '600001' stock_code,trade_date,'day' period,'fixture-daily' data_version,open open_price,high high_price,low low_price,amount,close close_price,case when trade_date='2026-12-22' then 0 else vol end volume,1 adj_factor from market_ingest.daily_price;
 delete from market_ingest.daily_price where trade_date='2026-12-22';create table market_ingest.daily_revision as select row_number() over(order by trade_date) id,source,'index_daily' dataset,trade_date,(trade_date+time '14:59') at time zone 'Asia/Shanghai' visible_at,false withdrawn,'full'::text revision_scope from market_ingest.session where is_open;
 create table market_ingest.daily_revision_row as select id revision_id,'000300.SH' object_code,jsonb_build_object('close',100) payload from market_ingest.daily_revision;
 insert into forward_seasons(id,title,starts,ends,capital) values(1,'S','2026-12-18','2026-12-23',100000);`} {
		if _, e = db.Exec(ddl); e != nil {
			t.Fatal(e)
		}
	}
	t.Setenv("FORWARD_ENABLED", "true")
	t.Setenv("FORWARD_WORKER_ENABLED", "false")

	t.Setenv("FORWARD_RPC_SECRET", "test-only-012345678901234567890123456789")
	_, ev := buildFormulaStackWithDailyFields(false)
	resolver := &versionFixture{formula}
	sc := ServiceContext{DB: db, MarketDataDB: db, Executor: strategy.NewFormulaExecutor(ev, dataport.NewInMemory()), StrategyResolver: resolver}
	if strings.Contains(formula, "RANK") {
		sc.Executor = boundedExecutor{sc.Executor}
		if _, err := db.Exec(`
 insert into security select i::text,exchange,asset_type,delisting_date,listing_date from security cross join generate_series(600002,600130)i;
 insert into market_ingest.security_reference select source,dataset,i||'.SH',list_date from market_ingest.security_reference cross join generate_series(600002,600130)i;
 insert into market_bar select i::text,trade_date,period,data_version,open_price,high_price,low_price,amount,case when close_price=11 then 10.5 else 9 end,volume,adj_factor from market_bar cross join generate_series(600002,600130)i;
 insert into market_ingest.daily_price select source,trade_date,dataset,i||'.SH',open,high,low,case when close=11 then 10.5 else 9 end,pre_close,vol,amount from market_ingest.daily_price cross join generate_series(600002,600130)i;
 insert into market_ingest.stock_suspension select source,i||'.SH',trade_date,suspend_type,suspend_timing from market_ingest.stock_suspension cross join generate_series(600002,600130)i`); err != nil {
			t.Fatal(err)
		}
	}
	if strings.Contains(formula, "MA(C,150)") {
		if _, err := db.Exec(`
 insert into trading_calendar select d::date,extract(isodow from d)<6 from generate_series(date '2026-04-01',date '2026-07-31',interval '1 day')d;
 insert into market_bar select '600001',trade_date,'day','fixture-daily',10,12,9,200,9,100,1 from trading_calendar where trade_date<'2026-08-01' and is_open;
 update security set listing_date='2026-04-01';
 update market_ingest.security_reference set list_date='2026-04-01'`); err != nil {
			t.Fatal(err)
		}
	}
	sc.startForward(matching.NewNextOpenEngine(matching.EngineConfig{}), nil)
	s := sc.Forward
	if setup != nil {
		setup(db, s)
		if !contest {
			return
		}
	}
	ctx := context.Background()
	zone := time.FixedZone("CN", 28800)
	now := time.Date(2026, 12, 18, 9, 0, 0, 0, zone)
	s.Now = func() time.Time { return now }
	p := map[string]any{"mode": "contest", "season_id": "1", "nickname": "tester", "display_name": "value", "public_consent": true, "strategy_id": "1", "version_id": "2"}
	if check {
		for i := 0; i < 10; i++ {
			start := time.Now()
			if _, err := s.Call(ctx, 7, "preview", "", p); err != nil {
				t.Fatal(err)
			}
			t.Logf("preview warm=%t time_us=%d connections=%d", i > 0, time.Since(start).Microseconds(), db.Stats().OpenConnections)
		}
	}
	v, e := s.Call(ctx, 7, "preview", "", p)
	if e != nil {
		t.Fatal("preview", e)
	}
	if strings.Contains(formula, "FILTER") && (v["filter_mode"] != "run_start_v1" || v["filter_start"] != "2026-12-18") {
		t.Errorf("wrong warmup description %v", v["rules"])
	}
	p["digest"] = v["digest"]
	var wg sync.WaitGroup
	var lock sync.Mutex
	created := 0
	var result map[string]any
	for i := 0; i < 6; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			a, err := s.Call(ctx, 7, "create", fmt.Sprint(i), p)
			if err == nil {
				lock.Lock()
				created++
				result = a
				lock.Unlock()
			}
		}()
	}
	wg.Wait()
	if created != 1 {
		t.Fatalf("expected one entry, got %d", created)
	}
	if check {
		version := "1"
		if strings.Contains(formula, "FILTER") {
			version = "2"
		}
		var ok bool
		if err := db.QueryRow("select coalesce(payload::text,'')<>'' and convert_from(payload,'UTF8')::jsonb->'Plan'->>'Version'=$1 from forward_snapshots", version).Scan(&ok); err != nil || !ok {
			t.Fatalf("missing frozen execution plan: %v", err)
		}
	}
	if check {
		at := time.Date(2026, 12, 18, 15, 0, 0, 0, zone)
		data, _, err := s.Bars(ctx, at, 5)
		if err != nil || data["600001"][4].Close != 11 {
			t.Fatal("initial published bars", err)
		}
		if _, err = db.Exec("update market_ingest.daily_price set close=12 where trade_date='2026-12-18';update market_ingest.batch set last_success_at=last_success_at+interval '1 minute' where trade_date='2026-12-18'"); err != nil {
			t.Fatal(err)
		}
		data, _, err = s.Bars(ctx, at, 5)
		if err != nil || data["600001"][4].Close != 12 {
			t.Error("stale published bars after correction", err)
		}
		if _, err = db.Exec("update market_ingest.daily_price set close=case when ts_code='600001.SH' then 11 else 10.5 end where trade_date='2026-12-18';update market_ingest.batch set last_success_at=last_success_at+interval '1 minute' where trade_date='2026-12-18'"); err != nil {
			t.Fatal(err)
		}
	}
	resolver.formula = "C < 1"
	if strings.Contains(formula, "RANK") {
		// Last batch has a missing bar. Failed partial attempts must never change the ledger.
		now = time.Date(2026, 12, 18, 16, 0, 0, 0, zone)
		runSQL := func(q string) {
			t.Helper()
			if _, err := db.Exec(q); err != nil {
				t.Fatal(err)
			}
		}
		blocked := func(want string) {
			t.Helper()
			if err := s.Step(ctx); err == nil {
				t.Fatal("incomplete history advanced")
			} else {
				t.Log(err)
			}
			var rev, days int
			var reason string
			if err := db.QueryRow("select revision,blocked,(select count(*) from forward_daily) from forward_accounts").Scan(&rev, &reason, &days); err != nil || rev != 0 || days != 0 || !strings.Contains(reason, want) {
				t.Fatalf("unexpected checkpoint rev=%d days=%d reason=%s err=%v", rev, days, reason, err)
			}
			runSQL("update forward_accounts set lease_until=null")
		}
		runSQL("update market_bar set data_version='other' where stock_code='600130' and trade_date='2026-08-03'")
		blocked("600130")
		runSQL("update market_bar set data_version='fixture-daily';delete from market_bar where stock_code='600130' and trade_date='2026-08-04'")
		blocked("600130 2026-08-04")
		runSQL("insert into market_ingest.stock_suspension values('daoshare','600130.SH','2026-08-04','S','上午')")
		blocked("600130 2026-08-04")
		runSQL("update market_ingest.stock_suspension set suspend_timing='全天' where trade_date='2026-08-04';update market_ingest.batch set status='partial' where dataset='suspend_d' and trade_date='2026-08-04'")
		blocked("600130 2026-08-04")
		// Older rows under a reused symbol precede its verified IPO.
		runSQL("update market_ingest.security_reference set list_date='2026-08-05' where ts_code='600002.SH'")
		runSQL("update market_ingest.batch set status='complete' where dataset='suspend_d' and trade_date='2026-08-04';delete from market_ingest.daily_price where ts_code='600130.SH' and trade_date='2026-08-04'")
	}
	if strings.Contains(formula, "FILTER") && !strings.Contains(formula, "RANK") {
		// An older versioned prefix predates published daily batches.
		if _, err := db.Exec("delete from market_ingest.daily_price where trade_date<'2026-09-01';delete from market_ingest.batch where trade_date<'2026-09-01'"); err != nil {
			t.Fatal(err)
		}
	}
	if strings.Contains(formula, "INDEX_CLOSE") {
		now = time.Date(2026, 12, 18, 16, 0, 0, 0, zone)
		if _, e = db.Exec("update market_ingest.daily_revision set withdrawn=true where trade_date='2026-12-18'"); e != nil {
			t.Fatal(e)
		}
		if e = s.Step(ctx); e == nil {
			t.Fatal("missing reference accepted")
		}
		t.Log(e)
		var blocked string
		var rev int
		if e = db.QueryRow("select blocked,revision from forward_accounts").Scan(&blocked, &rev); e != nil || rev != 0 || !strings.Contains(blocked, "000300.SH") || !strings.Contains(blocked, "2026-12-18") {
			t.Fatalf("missing reference detail %s rev=%d err=%v", blocked, rev, e)
		}
		if _, e = db.Exec("update market_ingest.daily_revision set withdrawn=false;delete from market_ingest.daily_revision where trade_date='2026-12-17';update forward_accounts set lease_until=null"); e != nil {
			t.Fatal(e)
		}
	}
	if !strings.Contains(formula, "RANK") {
		addTradingPeer(t, db)
	}
	for _, d := range [][2]int{{18, 16}, {21, 16}, {22, 16}, {23, 16}} {
		now = time.Date(2026, 12, d[0], d[1], 0, 0, 0, zone)
		if d[0] == 18 {
			if _, e = db.Exec("update market_ingest.batch set status='empty' where dataset='suspend_d' and trade_date='2026-12-18'"); e != nil {
				t.Fatal(e)
			}
			if e = s.Step(ctx); e == nil {
				t.Fatal("unconfirmed empty suspension report advanced account")
			}
			if _, e = db.Exec("update market_ingest.batch set status='complete' where dataset='suspend_d'; update forward_accounts set lease_until=null"); e != nil {
				t.Fatal(e)
			}
			if _, e = db.Exec("update market_ingest.batch set status='partial' where dataset='stk_limit' and trade_date='2026-12-18'"); e != nil {
				t.Fatal(e)
			}
			if e = s.Step(ctx); e == nil {
				t.Fatal("accepted incomplete batch")
			}
			if _, e = db.Exec("update market_ingest.batch set status='complete' where dataset='stk_limit'; update forward_accounts set lease_until=null"); e != nil {
				t.Fatal(e)
			}
		}
		if e = s.Step(ctx); e != nil {
			t.Fatalf("day %v: %v", d, e)
		}
		if strings.Contains(formula, "EMA") {
			var evidence string
			if err := db.QueryRow("select evidence from forward_events where phase='close' order by day limit 1").Scan(&evidence); err != nil || !strings.Contains(evidence, "2026-08-03") {
				t.Fatalf("missing history prefix: %s %v", evidence, err)
			}
		}
		if d[0] == 21 && d[1] == 16 {
			var px, fee, eq, cash float64
			var qty int
			if e = db.QueryRow("select (payload->>'price')::numeric,(payload->>'fee')::numeric,(payload->>'qty')::int from forward_fills").Scan(&px, &fee, &qty); e != nil {
				t.Fatal(e)
			}
			if e = db.QueryRow("select equity,(checkpoint#>>'{Port,Cash}')::numeric from forward_daily d join forward_accounts a on a.id=d.account_id where day='2026-12-21'").Scan(&eq, &cash); e != nil {
				t.Fatal(e)
			}
			if px < 10 || px > 10.02 || fee <= 0 || qty <= 0 || math.Abs(eq-cash-11*float64(qty)) > 0.01 || math.Abs(cash+px*float64(qty)+fee-100000) > 0.01 {
				t.Fatal("ledger mismatch", px, fee, qty, eq, cash)
			}

			var n int
			if e = db.QueryRow("select count(*) from forward_fills").Scan(&n); e != nil || n != 1 {
				t.Fatalf("expected V1 fill %d %v", n, e)
			}
		}
	}
	a, e := s.Call(ctx, 7, "detail", "", result)
	if e != nil || a["status"] != "finished" {
		t.Fatal(a, e)
	}
}

func TestForwardCalendarTail(t *testing.T) {
	dsn := os.Getenv("FORWARD_TEST_DSN")
	if dsn == "" {
		t.Skip("requires dedicated PostgreSQL")
	}
	u, e := url.Parse(dsn)
	if e != nil || u.Hostname() != "127.0.0.1" {
		t.Fatal("local only")
	}
	db, e := sql.Open("postgres", dsn)
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	name := fmt.Sprintf("calendar_test_%d", time.Now().UnixNano())
	if _, e = db.Exec("create database " + name); e != nil {
		t.Fatal(e)
	}
	defer db.Exec("drop database " + name)
	u.Path = "/" + name
	market, e := sql.Open("postgres", u.String())
	if e != nil {
		t.Fatal(e)
	}
	defer market.Close()
	if _, e = market.Exec("create schema market_ingest; create table market_ingest.session as select 'daoshare'::text source,date '2026-12-19' trade_date,false is_open"); e != nil {
		t.Fatal(e)
	}
	f := forwardMarket{db: market}
	day := time.Date(2026, 12, 19, 0, 0, 0, 0, time.UTC)
	if _, e = market.Exec("create table market_ingest.forward_calendar as select 'daoshare'::text source,'SSE'::text exchange,d::date trade_date,extract(isodow from d)<6 and d::date<>'2027-01-01' is_open from generate_series(date '2026-12-20',date '2027-01-05',interval '1 day')d"); e != nil {
		t.Fatal(e)
	}
	rangeDays, e := calendarRange(market)(t.Context(), day, day.AddDate(0, 0, 17))
	if e != nil || len(rangeDays) != 18 || rangeDays["2027-01-01"] || !rangeDays["2027-01-04"] {
		t.Fatal("incorrect interval", rangeDays, e)
	}
	tail, e := f.days(t.Context(), time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC))
	if e != nil || len(tail) != 3 || tail[1].Format(time.DateOnly) != "2027-01-04" {
		t.Errorf("cross year calendar: %v %v", tail, e)
	}
	if _, e = market.Exec("delete from market_ingest.forward_calendar where trade_date='2027-01-01'"); e != nil {
		t.Fatal(e)
	}
	if days, _ := f.days(t.Context(), time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC)); len(days) > 1 {
		t.Fatal("bridged missing date")
	}
	days, e := f.days(context.Background(), day)
	if e != nil || len(days) < 2 || days[0].Day() != 21 || days[1].Day() != 22 {
		t.Fatal("missing announced sessions", days, e)
	}
	if _, e = market.Exec("insert into market_ingest.session values('daoshare','2026-12-21',true)"); e != nil {
		t.Fatal(e)
	}
	if _, e = f.days(context.Background(), day); e == nil {
		t.Fatal("bridged internal calendar gap")
	}
	rangeDays, e = calendarRange(market)(t.Context(), day, day.AddDate(0, 0, 17))
	if _, filled := rangeDays["2026-12-20"]; e != nil || filled {
		t.Fatal("observation gap hidden", rangeDays, e)
	}
}

func (*versionFixture) ForwardAvailable(context.Context, int64) (bool, error) { return true, nil }

func TestForwardLongWindowStartsHalted(t *testing.T) {
	testExchange(t, "C>MA(C,150)", true, func(db *sql.DB, s *forward.Service) {
		ctx := context.Background()
		at := time.Date(2026, 12, 18, 15, 0, 0, 0, time.UTC)
		run := func(q string) {
			t.Helper()
			if _, err := db.Exec(q); err != nil {
				t.Fatal(err)
			}
		}
		run(`
   create view boundary_days as select trade_date,row_number() over(order by trade_date desc) n from trading_calendar where is_open and trade_date<='2026-12-18';
   delete from market_bar where trade_date in(select trade_date from boundary_days where n in(150,151));
   insert into market_ingest.stock_suspension select 'daoshare','600001.SH',trade_date,'S','全天' from boundary_days where n in(150,151);
   insert into market_ingest.batch select 'daoshare',trade_date,'suspend_d','complete',trade_date+time '15:01' from boundary_days where n=150`)
		read := func() (historyBars, error) {
			tx, err := db.BeginTx(ctx, nil)
			if err != nil {
				t.Fatal(err)
			}
			defer tx.Rollback()
			j := &job.BacktestJob{Execution: &job.ExecutionPlan{}, Universe: []string{"600001"}, DataVersion: "fixture-daily"}
			j.Config.LookbackBars = 150
			j.Range.End = at
			h, err := newHistoryExecutor(ctx, tx, j, nil, historyBars{"600001": {{Close: 11}}})
			if err != nil {
				return nil, err
			}
			return h.load(ctx, j.Universe)
		}
		if _, err := read(); err == nil {
			t.Fatal("uncommitted previous halt crossed")
		}
		run("insert into market_ingest.batch select 'daoshare',trade_date,'suspend_d','complete',trade_date+time '15:01' from boundary_days where n=151")
		bars, err := read()
		if err != nil || len(bars["600001"]) != 150 || !bars["600001"][0].Halted || bars["600001"][0].Close != 9 {
			t.Fatalf("confirmed boundary suspension should use last close without extending the formula window: %v", err)
		}
		run("update market_ingest.stock_suspension set suspend_timing='上午' where trade_date=(select trade_date from boundary_days where n=151)")
		if _, err := read(); err == nil {
			t.Fatal("partial halt crossed")
		}
		run("update market_ingest.stock_suspension set suspend_timing='全天';update market_bar set data_version='other' where trade_date=(select trade_date from boundary_days where n=152)")
		if _, err := read(); err == nil {
			t.Fatal("mixed price versions")
		}
		run("update market_bar set data_version='fixture-daily';update market_ingest.security_reference set list_date=(select trade_date from boundary_days where n=150)")
		if _, err := read(); err == nil {
			t.Fatal("borrowed pre-IPO price")
		}
		run("update market_ingest.security_reference set list_date='2026-04-01'")
	})
}

func TestForwardFilterResume(t *testing.T) {
	withExchange(t, "FILTER(C>10,2)", true, func(db *sql.DB, s *forward.Service) {
		addTradingPeer(t, db)
		// Use a separate owner fixture so this case cannot share state with another account.
		now := time.Date(2026, 12, 18, 10, 0, 0, 0, time.FixedZone("CN", 28800))
		s.Now = func() time.Time { return now }
		req := map[string]any{"strategy_id": "1", "version_id": "2", "capital": "100000", "start_date": "2026-12-18"}
		v, e := s.Call(t.Context(), 7, "preview", "", req)
		if e != nil {
			t.Fatal(e)
		}
		req["digest"] = v["digest"]
		if _, e = s.Call(t.Context(), 7, "create", "resume", req); e != nil {
			t.Fatal(e)
		}
		if _, e = s.Call(t.Context(), 7, "create", "resume", req); e != nil {
			t.Fatal(e)
		}
		// Baseline workers ignore unknown JSON fields and only check Engine.
		var legacyReadable bool
		if e = db.QueryRow("select (convert_from(payload,'UTF8')::jsonb->>'Engine')='daily-v1' from forward_snapshots").Scan(&legacyReadable); e != nil || legacyReadable {
			t.Fatalf("legacy worker can claim FILTER checkpoint: %t, %v", legacyReadable, e)
		}
		for i, d := range []int{18, 21, 22, 23, 24} {
			now = time.Date(2026, 12, d, 16, 0, 0, 0, now.Location())
			if i == 2 {
				if _, e = db.Exec("update market_ingest.batch set status='partial' where trade_date='2026-12-22' and dataset='suspend_d'"); e != nil {
					t.Fatal(e)
				}
				if e = s.Step(t.Context()); e == nil {
					t.Fatal("advanced without evidence")
				}
				var rev int
				if e = db.QueryRow("select revision from forward_accounts").Scan(&rev); e != nil || rev != 2 {
					t.Fatal(e, rev)
				}
				if _, e = db.Exec("update market_ingest.batch set status='complete';update forward_accounts set lease_until=null"); e != nil {
					t.Fatal(e)
				}
			}
			if e = s.Step(t.Context()); e != nil {
				t.Fatal(i, e)
			}
			var rev, remaining, value int
			var last string
			if e = db.QueryRow(`select revision,(s.value->>'Remaining')::int,s.value->>'Last',(s.value#>>'{Outputs,-1,Value}')::int from forward_accounts a cross join lateral jsonb_each(a.checkpoint#>'{Filters,States}') s where s.key like '600001:%'`).Scan(&rev, &remaining, &last, &value); e != nil || rev != i+1 || remaining != []int{2, 1, 1, 0, 2}[i] || value != []int{1, 0, 0, 0, 1}[i] {
				t.Fatal(i, e, rev, remaining, last, value)
			}
		}
	}, false)
}
