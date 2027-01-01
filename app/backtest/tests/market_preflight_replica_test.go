//go:build integration && replaybench && (darwin || linux)

package tests

import (
	"database/sql"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/agoXQ/QuantLab/app/backtest/domain/strategysync"
	pg "github.com/agoXQ/QuantLab/app/backtest/infrastructure/repository/postgres"
	market "github.com/agoXQ/QuantLab/app/market/infrastructure/postgres"
	"github.com/lib/pq"
)

// Synthetic sessions, listings, prices and rules. The distribution reproduces
// the observed totals, without copying any account or market data.
func TestMarketPreflightReplica(t *testing.T) {
	if os.Getenv("QL_SYNTHETIC_WIDE") != "1" {
		t.Skip("opt in with a new isolated database")
	}
	t.Setenv("MCP_SAVE_SECRET", strings.Repeat("m", 32))
	t.Setenv("MCP_BACKTEST_SECRET", strings.Repeat("s", 32))
	t.Setenv("QL_HISTORY_SHA", "")
	t.Setenv("QL_RETIRED_SHA", "")
	t.Setenv("REPLAY_WORKLOAD", "synthetic")
	db, err := sql.Open("postgres", os.Getenv("MCP_TEST_DSN"))
	check(t, err)
	var empty bool
	check(t, db.QueryRow(`select not exists(select from pg_class c join pg_namespace n on c.relnamespace=n.oid where n.nspname not like 'pg_%' and n.nspname<>'information_schema')`).Scan(&empty))
	check(t, db.Close())
	if !empty {
		t.Fatal("requires a fresh empty database")
	}
	db = researchDB(t)
	check(t, market.EnsureSchema(t.Context(), db))
	_, err = db.Exec(`
 create schema market_ingest;
 create table market_ingest.daily_revision(id bigint primary key,source text default 'daoshare',dataset text,trade_date date,visible_at timestamptz default now(),withdrawn boolean default false, revision_scope text default 'full');
 create table market_ingest.daily_revision_row(revision_id bigint,object_code text,payload jsonb);
 create temp table dates as select i,case when i<=60 then date '2023-10-09'+((i-1)*83/59) else date '2024-01-02'+((i-61)*(date '2026-12-16'-date '2024-01-02')/715) end d from generate_series(1,776) i;
 insert into trading_calendar(trade_date,is_open) select x,d is not null from generate_series(date '2023-10-09',date '2026-12-16',interval '1 day') x left join dates on d=x::date;
 create temp table pool as select i,case when i<=360 then (920000+i)::text when i<=3000 then lpad(i::text,6,'0') else (600000+i)::text end code,
 case when i<=360 then 'BSE' when i<=3000 then 'SZSE' else 'SSE' end venue,
 case when i<=132 then 497+(i<=43)::int when i=133 then 12 when i between 361 and 617 then 387+(i<=400)::int when i=618 then 8 else 0 end prior,
 case when i between 134 and 156 then 4+(i<136)::int when i between 619 and 1232 then 4+(i<1130)::int else 0 end gaps from generate_series(1,5588) i;
 insert into security(stock_code,exchange,listing_date) select code,venue,case when venue<>'BSE' then d end from pool join dates on dates.i=prior+1;
 insert into market_ingest.daily_revision(id,dataset,trade_date) values(1,'stock_basic','2026-12-16');
 insert into market_ingest.daily_revision_row select 1,code||'.BJ',jsonb_build_object('exchange','BSE','ts_code',code||'.BJ','list_date',d) from pool join dates on dates.i=prior+1 where venue='BSE';
 insert into market_ingest.daily_revision(id,dataset,trade_date) select i,'stk_limit',d from dates where i>60;
 insert into market_bar(stock_code,trade_date,period,open_price,high_price,low_price,close_price,volume,amount,adj_factor,data_version)
 select code,d,'day',10,11,9,10,10000,100000,1,'tushare-daily-raw-v1' from pool p cross join dates t where not (p.i between 1300 and 3607 and t.i=100) and t.i>prior and not(t.i>60 and t.i<=60+gaps);
 insert into market_ingest.daily_revision_row select t.i,x.c,jsonb_build_object('ts_code',x.c,'trade_date',to_char(d,'YYYYMMDD'),'up_limit',12,'down_limit',8) from dates t cross join (select code||case venue when 'BSE' then '.BJ' when 'SZSE' then '.SZ' else '.SH' end c from pool) x where t.i>60;
 create schema bao_history_v1;
 create table bao_history_v1.listings(symbol text,ipo date);
 insert into market_ingest.daily_revision(id,dataset,trade_date) select 1000,'suspend_d',d from dates where i=100;
 create table bao_history_v1.latest as
 select p.i::bigint id,case venue when 'SZSE' then 'sz.' else 'sh.' end||code symbol,
 d trade_date,false is_index, true gap,false trading,'HALT_MATCH'::text verdict,
 '{"source":"baostock","adjustflag":"3","previous_close":10,"reference":{"suspend_d":{"suspend_type":"S"},"revision_ids":{"suspend_d":1000}}}'::jsonb evidence,
 '[10,10,10,10]'::jsonb bar from pool p join dates t on t.i=100 where p.i between 1300 and 3607;
 create index on market_ingest.daily_revision_row(revision_id,object_code);
 analyze market_bar; analyze market_ingest.daily_revision_row; analyze security;`)
	check(t, err)
	var codes []string
	check(t, db.QueryRow("select array_agg(stock_code order by stock_code) from security").Scan(pq.Array(&codes)))
	src := researchSource{&strategysync.StrategySnapshot{StrategyID: 1, VersionID: 2, AuthorID: benchOwner, FormulaProfile: "tdx_daily_v1", FormulaText: "CODELIKE('920001') AND MA(CLOSE,60) >= REF(LLV(LOW,5),1)"}}
	b := wireServiceBench(t, db, codes, src, "none")
	ctx := t.Context()
	for _, mode := range []string{"strict", "research"} {
		opts := benchJSON{"data_quality_mode": mode}
		q := benchJSON{"strategy_id": "1", "version_id": "2", "start": "2024-01-01", "end": "2026-12-16", "options": opts}
		start := time.Now()
		r := b.call(t, ctx, "backtest_preview", q)
		for r["reason"] == "PREFLIGHT_PENDING" {
			time.Sleep(2 * time.Second)
			opts["preflight_id"] = r["preflight_id"]
			r = b.call(t, ctx, "backtest_preview", q)
		}
		cov, _ := r["coverage"].(benchJSON)
		t.Log(mode, time.Since(start), r["reason"], r["can_submit"], r["universe_count"], r["excluded_count"], cov["warmup_start"], cov["sessions"], cov["missing"], cov["unlisted"], cov["suspended"], r["opening_limits"], r["effective_opening_limits"])
		wantMissing, wantUnlisted := 3061, 165166
		if mode == "strict" {
			// The research rollout leaves the prior strict listing boundaries in place.
			wantMissing, wantUnlisted = 68720, 99507
		}
		if cov["suspended"] != float64(2308) || cov["missing"] != float64(wantMissing) || cov["unlisted"] != float64(wantUnlisted) || cov["warmup_start"] != "2023-10-09" || cov["sessions"] != float64(716) {
			t.Error("unexpected coverage totals", cov)
		}
		if mode == "strict" {
			if r["reason"] != "PRICE_GAP" || r["can_submit"] != false {
				t.Fatal("strict did not reject gaps")
			}
			continue
		}
		all, _ := r["opening_limits"].(benchJSON)
		kept, _ := r["effective_opening_limits"].(benchJSON)
		if all["verified_bars"] != float64(3853833) || all["unverified_bars"] != float64(0) || kept["verified_bars"] != float64(3400802) || kept["unverified_bars"] != float64(0) {
			t.Fatal("opening proof totals", all, kept)
		}
		if r["can_submit"] != true || r["excluded_count"] != float64(637) || r["universe_count"] != float64(4951) {
			t.Fatal("research not ready with complete effective limits")
		}
		_, ids := b.submit(t, ctx, []benchJSON{r})
		id, err := pg.NewJobRepository(db).NextDelivery(ctx)
		check(t, err)
		if id != ids[0] {
			t.Fatal("unexpected delivery")
		}
		check(t, b.engine.RunQueued(ctx, id))
		report := b.call(t, ctx, "backtest_report", benchJSON{"job_id": fmt.Sprint(id)})
		if report["job_id"] != fmt.Sprint(id) {
			t.Fatal("report unavailable")
		}
		var completed bool
		check(t, db.QueryRow("SELECT status='COMPLETED' FROM backtest_job WHERE id=$1", id).Scan(&completed))
		if !completed {
			t.Fatal("job is not complete")
		}
		t.Log("synthetic report readable", id, time.Since(start))
	}
}
