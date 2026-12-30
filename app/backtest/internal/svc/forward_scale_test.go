package svc

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"testing"
	"time"

	job "github.com/agoXQ/QuantLab/app/backtest/domain/backtestjob"
	"github.com/agoXQ/QuantLab/app/backtest/domain/executor"
	"github.com/agoXQ/QuantLab/app/backtest/infrastructure/strategy"
	"github.com/agoXQ/QuantLab/app/formula/infrastructure/dataport"
	"github.com/agoXQ/QuantLab/pkg/replaydata"
)

// Run the opt-in pressure test in a memory-limited process, with PostgreSQL
// outside the process limit. The daily view generates only the requested codes.
func TestForwardHistoryMarketScale(t *testing.T) {
	dsn := os.Getenv("FORWARD_SCALE_DSN")
	if dsn == "" {
		t.Skip("requires isolated loopback PostgreSQL and memory budget")
	}
	u, err := url.Parse(dsn)
	if err != nil || u.Hostname() != "127.0.0.1" {
		t.Fatal("loopback database required")
	}
	admin, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close()
	name := fmt.Sprintf("history_test_%d", time.Now().UnixNano())
	if _, err = admin.Exec("create database " + name); err != nil {
		t.Fatal(err)
	}
	defer admin.Exec("drop database " + name)
	u.Path = "/" + name
	db, err := sql.Open("postgres", u.String())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 310*time.Second)
	defer cancel()
	_, err = db.ExecContext(ctx, `
 create schema market_ingest;
 create table market_ingest.daily_revision(id bigint,source text,dataset text,trade_date date,visible_at timestamptz,withdrawn boolean,revision_scope text);
 create table market_ingest.daily_revision_row(revision_id bigint,object_code text,payload jsonb);
 create table market_ingest.session as select 'daoshare'::text source,date '2026-12-25'-i trade_date,true is_open from generate_series(0,1555)i;
 create table trading_calendar as select trade_date,is_open from market_ingest.session;
 create table market_ingest.batch as select source,trade_date,dataset,'complete'::text status,trade_date+time '15:02' last_success_at from market_ingest.session cross join unnest(array['daily','suspend_d','stk_limit'])dataset where trade_date='2026-12-25';
 create table market_ingest.stock_suspension(source text,ts_code text,trade_date date,suspend_type text,suspend_timing text);
 create table security as select lpad(i::text,6,'0') stock_code,'SSE' exchange,'STOCK' asset_type,date '2026-12-25'-1555 listing_date,null::date delisting_date from generate_series(1,5577)i;
 create unique index on security(stock_code);
 analyze security;
 create table data_version as select 'fixture' version,now() created_at;
 create view market_bar as select stock_code,trade_date,'day'::text period,'fixture'::text data_version,10 open_price,13 high_price,9 low_price,case when stock_code='005577' then 12 else 11 end close_price,1000 volume,200 amount from security cross join trading_calendar;
 create view market_ingest.daily_price as select 'daoshare'::text source,trade_date,'daily'::text dataset,stock_code||'.SH' ts_code,open_price open,high_price high,low_price low,close_price close,10 pre_close,10 vol,0.2 amount from market_bar where trade_date='2026-12-25';
 `)
	if err != nil {
		t.Fatal(err)
	}
	_, ev := buildFormulaStackWithDailyFields(false)
	base := strategy.NewFormulaExecutor(ev, dataport.NewInMemory())
	input := forwardInputs(db, boundedExecutor{base})
	j := &job.BacktestJob{FormulaProfile: "tdx_daily_v1", Formula: "FILTER(C>O,4) AND RANK(C)=1", Execution: &job.ExecutionPlan{History: true}}
	at := time.Date(2026, 12, 25, 15, 0, 0, 0, time.UTC)
	evidence, err := input(ctx, j, at, func(today historyBars, ex executor.StrategyExecutor) error {
		if len(today) != 5577 || len(j.Universe) != 5577 || j.Config.LookbackBars != 1556 {
			t.Fatal("history truncated")
		}
		req := executor.Request{Universe: j.Universe, Formula: j.Formula, FormulaProfile: j.FormulaProfile, DataVersion: j.DataVersion, AsOfDate: at, LookbackBars: j.Config.LookbackBars, Bars: today}
		result, err := ex.Execute(replaydata.With(ctx, j.Config.ReplayData), req)
		if err != nil {
			return err
		}
		if len(result.Signals) != 1 || result.Signals[0].StockCode != "005577" {
			t.Fatalf("global result %+v", result.Signals)
		}
		return nil
	})
	if err != nil || evidence == "" {
		t.Fatal(err)
	}

	for _, n := range []int{1, 250} {
		started := time.Now()
		run := replaydata.NewFilterRun("2026-12-25", "load-test")
		run.Keep = 1
		scope := replaydata.WithFilters(ctx, run)
		j := &job.BacktestJob{FormulaProfile: "tdx_daily_v1", Formula: fmt.Sprintf("FILTER(C>=MA(C,%d),2) AND RANK(C)=1", n), Execution: &job.ExecutionPlan{Version: 2}, Config: job.Config{FilterMode: "run_start_v1", LookbackBars: n, FilterStart: run.Start, DependencyDigest: run.Digest}}
		baseInput := forwardInputs(db, base)
		evidence, err := baseInput(scope, j, at, func(today historyBars, ex executor.StrategyExecutor) error {
			req := executor.Request{Universe: j.Universe, Formula: j.Formula, FormulaProfile: j.FormulaProfile, DataVersion: j.DataVersion, AsOfDate: at, LookbackBars: n, Bars: today}
			result, err := ex.Execute(scope, req)
			if err != nil {
				return err
			}
			if len(result.Signals) != 1 || result.Signals[0].StockCode != "005577" {
				t.Fatalf("bars=%d states=%d ranked=%d", n, len(run.States), len(result.Signals))
			}
			return nil
		})
		if err != nil || evidence == "" || len(run.States) != 5577 {
			t.Fatalf("states %d err %v", len(run.States), err)
		}
		for i := 0; i < 3; i++ {
			b, e := json.Marshal(run)
			if e != nil {
				t.Fatal(e)
			}
			run = new(replaydata.FilterRun)
			if json.Unmarshal(b, run) != nil || run.Check("2026-12-25", "load-test") != nil {
				t.Fatal("recovery")
			}
			if i == 2 {
				t.Logf("symbols=%d bars=%d elapsed=%v checkpoint=%d", len(run.States), n, time.Since(started), len(b))
			}
		}
		if time.Since(started) > 150*time.Second {
			t.Fatal("close exceeded lease budget")
		}
	}
}
