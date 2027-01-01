package svc

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"runtime"
	"testing"
	"time"

	"github.com/agoXQ/QuantLab/app/backtest/application/forward"
	job "github.com/agoXQ/QuantLab/app/backtest/domain/backtestjob"
	"github.com/agoXQ/QuantLab/app/backtest/domain/executor"
	"github.com/agoXQ/QuantLab/pkg/replaydata"
)

// Compare the strict adapter to the finite one in the same isolated
// database. This opt-in test needs pg_stat_statements for query counts.
func TestFiniteScale(t *testing.T) {
	if os.Getenv("FORWARD_SCALE_DSN") == "" {
		t.Skip("requires isolated loopback PostgreSQL")
	}
	t.Setenv("FORWARD_TEST_DSN", os.Getenv("FORWARD_SCALE_DSN"))
	withExchange(t, "C>10", false, func(db *sql.DB, s *forward.Service) {
		f := &windowFixture{db: db, t: t}
		f.exec(`create extension if not exists pg_stat_statements;
 truncate security,market_ingest.daily_price,market_ingest.session,market_ingest.batch,trading_calendar,market_bar,market_ingest.stock_suspension;
 insert into security select lpad(i::text,6,'0'),'SSE','STOCK',null,date '2025-01-01' from generate_series(1,5577)i;
 insert into trading_calendar select date '2026-12-31'-i,true from generate_series(0,249)i;
 insert into market_ingest.session select 'daoshare',trade_date,true from trading_calendar;
 insert into market_ingest.batch select 'daoshare',trade_date,dataset,'complete',trade_date+time '16:00' from trading_calendar cross join unnest(array['daily','suspend_d','stk_limit'])dataset;
 insert into market_bar select stock_code,trade_date,'day','fixture-daily',10,13,9,200,case when stock_code='005577' then 12 else 11 end,1000,1 from security cross join trading_calendar;
 create index on market_bar(stock_code,trade_date);
 insert into market_ingest.daily_price select 'daoshare',trade_date,'daily',stock_code||'.SH',10,13,9,close_price,10,10,1 from market_bar where trade_date>=date '2026-12-31'-127;
 create index on market_ingest.daily_price(ts_code,trade_date);
 analyze market_bar; analyze market_ingest.daily_price; analyze security;`)
		at := time.Date(2026, 12, 31, 15, 0, 0, 0, time.UTC)
		stats := func() (int, int) {
			var calls, rows int
			err := db.QueryRow("select coalesce(sum(calls),0),coalesce(sum(rows),0) from pg_stat_statements where dbid=(select oid from pg_database where datname=current_database()) and query not like '%pg_stat_statements%'").Scan(&calls, &rows)
			if err != nil {
				t.Fatal(err)
			}
			return calls, rows
		}
		for _, gap := range []bool{false, true} {
			if gap {
				f.exec(`delete from market_ingest.daily_price where ts_code='005576.SH' and trade_date='2026-12-31';
 delete from market_ingest.daily_price where ts_code='005575.SH' and trade_date='2026-12-30';
 delete from market_bar where stock_code in ('005575','005576') and trade_date='2026-12-30';
 update market_ingest.batch set last_success_at=last_success_at+interval '1 second' where trade_date='2026-12-31'`)
			}
			for _, n := range []int{1, 60, 128, 129, 250} {
				for _, finite := range []bool{false, true} {
					for pass := 0; pass < 2; pass++ {
						j := &job.BacktestJob{FormulaProfile: "tdx_daily_v1", Formula: "RANK(C)=1", Execution: &job.ExecutionPlan{Version: 1}, Config: job.Config{LookbackBars: n}}
						if n == 250 {
							j.Config.FilterMode = "run_start_v1"
							j.Config.FilterStart = "2026-12-31"
							j.Config.DependencyDigest = "fixture"
							j.Formula = "FILTER(C>O,2) AND RANK(C)=1"
							j.Execution.Version = 2
						}
						ctx := t.Context()
						if n == 250 {
							ctx = replaydata.WithFilters(ctx, replaydata.NewFilterRun(j.Config.FilterStart, "fixture"))
						}
						count := 0
						var start time.Time
						var setup time.Duration
						consume := func(today historyBars, ex executor.StrategyExecutor) error {
							setup = time.Since(start)
							count = len(today)
							req := executor.Request{Universe: j.Universe, Formula: j.Formula, FormulaProfile: j.FormulaProfile, DataVersion: j.DataVersion, AsOfDate: at, LookbackBars: n, Bars: today}
							res, err := ex.Execute(replaydata.With(ctx, j.Config.ReplayData), req)
							if err != nil {
								return err
							}
							if len(res.Signals) != 1 || res.Signals[0].StockCode != "005577" {
								return fmt.Errorf("unexpected rank: %v", res.Signals)
							}
							return nil
						}
						c0, r0 := stats()
						start = time.Now()
						var err error
						var report forward.WindowReport
						if finite {
							_, report, err = s.FiniteInputs(ctx, j, at, forward.Protected{}, consume)
						} else {
							_, err = s.Inputs(ctx, j, at, consume)
						}
						duration := time.Since(start)
						calls, rows := stats()
						calls -= c0
						rows -= r0
						var mem runtime.MemStats
						runtime.ReadMemStats(&mem)
						payload, _ := json.Marshal(report)
						t.Logf("gap=%t n=%d finite=%t pass=%d elapsed=%v setup=%v queries=%d rows=%d heapMiB=%d included=%d excluded=%d reportBytes=%d err=%v", gap, n, finite, pass, duration, setup, calls, rows, mem.HeapAlloc>>20, count, report.Gaps, len(payload), err)
						if duration > 150*time.Second || calls > 450 {
							t.Fatal("exceeds close budget")
						}
						if gap && !finite {
							if n > 1 && err == nil {
								t.Fatal("strict reader missed historical gap")
							}
							continue
						}
						want := 5577
						if gap {
							want--
							if n > 1 {
								want--
							}
						}
						if err != nil || count != want || finite && report.Gaps != 5577-want {
							t.Fatal("bad coverage", n, err, count)
						}
					}
				}
			}
		}
	}, false)
}
