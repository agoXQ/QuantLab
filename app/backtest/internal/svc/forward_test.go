package svc

import (
	"context"
	"database/sql"
	"fmt"
	"net/url"
	"os"
	"sync"
	"testing"
	"time"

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

func TestForwardLocalExchange(t *testing.T) {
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
 create table market_ingest.daily_price as select source,trade_date,'daily'::text dataset,'600001.SH'::text ts_code,10 open,12 high,9 low,case when trade_date<'2026-12-18' then 9 else 11 end close,10 pre_close,1000 vol,200 amount from market_ingest.session where is_open;
 create table market_ingest.stock_suspension(source text,ts_code text,trade_date date,suspend_type text,suspend_timing text);
 create table market_ingest.stock_price_limit as select source,trade_date,ts_code,11 up_limit,9 down_limit from market_ingest.daily_price;
 insert into market_ingest.stock_suspension values('daoshare','600001.SH','2026-12-22','S','全天');
 delete from market_ingest.daily_price where trade_date='2026-12-22';
 insert into forward_seasons(id,title,starts,ends,capital) values(1,'S','2026-12-18','2026-12-23',100000);`} {
		if _, e = db.Exec(ddl); e != nil {
			t.Fatal(e)
		}
	}
	t.Setenv("FORWARD_ENABLED", "true")
	t.Setenv("FORWARD_WORKER_ENABLED", "false")
	t.Setenv("FORWARD_DAOSHARE_TOKEN", "")
	t.Setenv("FORWARD_RPC_SECRET", "test-only-012345678901234567890123456789")
	_, ev := buildFormulaStackWithDailyFields(false)
	resolver := &versionFixture{"C > 10"}
	sc := ServiceContext{DB: db, MarketDataDB: db, Executor: strategy.NewFormulaExecutor(ev, dataport.NewInMemory()), StrategyResolver: resolver}
	sc.startForward(matching.NewNextOpenEngine(matching.EngineConfig{}), nil)
	s := sc.Forward
	ctx := context.Background()
	zone := time.FixedZone("CN", 28800)
	now := time.Date(2026, 12, 18, 9, 0, 0, 0, zone)
	s.Now = func() time.Time { return now }
	p := map[string]any{"mode": "contest", "season_id": "1", "nickname": "tester", "display_name": "value", "public_consent": true, "strategy_id": "1", "version_id": "2"}
	v, e := s.Call(ctx, 7, "preview", "", p)
	if e != nil {
		t.Fatal("preview", e)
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
	resolver.formula = "C < 1"
	for _, d := range [][2]int{{18, 16}, {21, 10}, {21, 16}, {22, 16}, {23, 16}} {
		now = time.Date(2026, 12, d[0], d[1], 0, 0, 0, zone)
		if e = s.Step(ctx); e != nil {
			t.Fatalf("day %v: %v", d, e)
		}
		if d[0] == 21 && d[1] == 10 {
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
