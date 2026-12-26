//go:build integration

package tests

import (
	"context"
	"database/sql"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	app "github.com/agoXQ/QuantLab/app/backtest/application/backtest"
	job "github.com/agoXQ/QuantLab/app/backtest/domain/backtestjob"
	vo "github.com/agoXQ/QuantLab/app/backtest/domain/valueobject"
	"github.com/agoXQ/QuantLab/app/backtest/infrastructure/frozen"
	adapter "github.com/agoXQ/QuantLab/app/backtest/infrastructure/marketdata"
	"github.com/agoXQ/QuantLab/app/backtest/infrastructure/repository/memory"
	market "github.com/agoXQ/QuantLab/app/market/application/market"
	pg "github.com/agoXQ/QuantLab/app/market/infrastructure/postgres"
	"github.com/agoXQ/QuantLab/pkg/replaymetrics"
	"github.com/agoXQ/QuantLab/pkg/tradingplan"
	_ "github.com/lib/pq"
)

// Keep the deterministic job/output repositories and their clock, while using
// the real SQL adapter, frozen store, runner, evaluator and matching engine.
type replayWindowJobs struct{ job.Repository }

func (replayWindowJobs) BeginOutput(ctx context.Context, _ *job.BacktestJob) (context.Context, func(), error) {
	return ctx, func() {}, nil
}

func TestReplayWindowDifferential(t *testing.T) {
	dsn := os.Getenv("QL_TEST_PG")
	if dsn == "" {
		t.Skip("set QL_TEST_PG for the isolated replay comparison")
	}
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	// Session-local tables and a pinned connection prevent fixture data from
	// crossing into other test runs. Use a sparse stock and omitted zeroes.
	if _, err = db.ExecContext(t.Context(), `
        CREATE TEMP TABLE trading_calendar(trade_date date PRIMARY KEY,is_open bool);
        CREATE TEMP TABLE market_bar(stock_code text,trade_date date,period text,
            open_price numeric,high_price numeric,low_price numeric,close_price numeric,
            volume bigint,amount numeric,adj_factor numeric,data_version text,
            UNIQUE(stock_code,trade_date,period,data_version));
        CREATE TEMP TABLE replay_block(digest text PRIMARY KEY,payload bytea NOT NULL);
        CREATE TEMP TABLE replay_manifest(snapshot_id text PRIMARY KEY,owner_id bigint,manifest bytea,state text DEFAULT 'ready');
        CREATE TEMP TABLE replay_part(snapshot_id text,digest text,PRIMARY KEY(snapshot_id,digest));
        CREATE TEMP TABLE replay_ref(kind text,subject_id text,snapshot_id text);
        INSERT INTO trading_calendar SELECT DATE '2024-01-01'+n,true FROM generate_series(-5,120) n;
        INSERT INTO market_bar
            SELECT lpad(k::text,6,'0'),DATE '2024-01-01'+n,'day',p,p+1,p-1,
               CASE WHEN k=2 AND n=60 THEN 0 ELSE p END,
               CASE WHEN k=2 AND n=60 THEN 0 ELSE 500000 END,
               CASE WHEN k=2 AND n=60 THEN NULL ELSE 500000*p END,1,'fixture'
            FROM generate_series(-5,120) n CROSS JOIN generate_series(1,12) k
            CROSS JOIN LATERAL (SELECT (1000+k*50+(n*k+100)%27)::numeric/100 AS p) x
            WHERE NOT(k=3 AND n BETWEEN 58 AND 62);`); err != nil {
		t.Fatal(err)
	}
	store := frozen.Store{DB: db}
	provider := adapter.NewFromMarketServiceWithBars(market.NewService(market.Dependencies{Calendar: pg.NewCalendarRepository(db)}), pg.NewMarketBarRepository(db), "pre")
	start := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
	run := func(t *testing.T, research bool, off ...string) *runTrace {
		t.Helper()
		f := newFixture(t)
		obs := &traceExecutor{StrategyExecutor: f.executor}
		f.deps.Executor = obs
		f.deps.Explains = memory.NewExplainRepository()
		f.deps.MarketData = provider
		f.deps.Jobs = replayWindowJobs{f.deps.Jobs}
		f.deps.OpenFrozen = store.Open
		f.deps.VerifyCoverage = store.Verify
		svc := app.NewService(f.deps)
		req := app.CreateBacktestRequest{
			UserID: 1, InitialCapital: 1e6, Formula: "RANK(CLOSE)=1", FormulaProfile: "tdx_daily_v1",
			Universe: []string{"000001", "000002", "000003", "000004", "000005", "000006", "000007", "000008", "000009", "000010", "000011", "000012"},
			Range:    vo.DateRange{Start: start, End: start.AddDate(0, 0, 120)}, DataVersion: "fixture",
			Config: job.Config{LookbackBars: 60, SellRule: "HOLD_DAYS>=2", MaxPositionCount: 3},
		}
		if research {
			req.Formula = "CLOSE>0"
			req.Config.SellRule = "MA(CLOSE,5)<MA(CLOSE,60)"
			req.Config.TradingPlan = &tradingplan.Plan{Version: 2, EntryMode: "direct", PositionMode: "equal", ExitMode: "clear", MaxPositions: 10, BuySteps: []*tradingplan.Step{{Ratio: 1}}}
		}
		ctx, counter := replaymetrics.Observe(replaymetrics.Without(t.Context(), off...))
		c, err := svc.Create(ctx, req)
		if err != nil {
			t.Fatal(err)
		}
		if research {
			c.Job.Generation = 1
			c.Job.Config.CoverageDigest = "input"
			c.Job.Config.WarmupStart = start.AddDate(0, 0, -5).Format(time.DateOnly)
			tx, err := db.BeginTx(ctx, nil)
			if err != nil {
				t.Fatal(err)
			}
			defer tx.Rollback()
			if err = store.Capture(ctx, tx, tx, c.Job, t.Name()); err != nil {
				t.Fatal(err)
			}
			if err = tx.Commit(); err != nil {
				t.Fatal(err)
			}
			if err = f.deps.Jobs.Update(ctx, c.Job); err != nil {
				t.Fatal(err)
			}
		}
		result, err := svc.Run(ctx, c.Job.ID)
		if err != nil {
			t.Fatal(err)
		}
		logs, err := svc.GetExplanations(ctx, c.Job.ID, 121)
		if err != nil || len(logs) != 121 || len(result.Snapshots) != 121 || len(result.Trades) == 0 {
			t.Fatalf("incomplete replay: %v", err)
		}
		return &runTrace{RunResult: result, Logs: logs, Rows: obs.rows, Counters: counter.Snapshot()}
	}

	for _, research := range []bool{false, true} {
		name := "ordinary"
		features := []string{"index", "daily"}
		if research {
			name = "research"
			features = []string{"index", "digest", "carry", "decode"}
		}
		t.Run(name, func(t *testing.T) {
			// Include the reference run in the work assertions, so an ignored
			// test switch cannot make an optimized run its own control.
			checked := func(t *testing.T, off ...string) *runTrace {
				t.Helper()
				got := run(t, research, off...)
				v := got.Counters
				want := int64(121*12 - 5)
				if research {
					want += 5 * 12
					hits, digests := int64(2), int64(0)
					if slices.Contains(off, "carry") {
						hits = 0
					}
					if !slices.Contains(off, "digest") {
						// Five blocks at publish and each of two verification passes.
						digests = 3*5 + hits
					}
					if v["carry_hits"] != hits || v["decodes"] != 7-hits || v["digest_reads"] != digests || v["payload_reads"] != 22-digests || v["cache_live_bytes"] != 0 {
						t.Fatalf("frozen reads with %v disabled: %v", off, v)
					}
				} else {
					direct := int64(3)
					if slices.Contains(off, "daily") {
						direct = 0
					}
					if v["direct_queries"] != direct || v["ranked_queries"] != 3-direct || v["batch_calls"] != 3 {
						t.Fatalf("ordinary reads with %v disabled: %v", off, v)
					}
				}
				if slices.Contains(off, "index") {
					want += v["history_rows"]
				}
				if v["index_rows"] != want || v["history_rows"] == 0 {
					t.Fatalf("index with %v disabled: %v", off, v)
				}
				return got
			}
			ref := checked(t, features...)
			compare := func(t *testing.T, off ...string) {
				got := checked(t, off...)
				if err := compareTrace(ref, got); err != nil {
					t.Fatal(err)
				}
			}
			for i, enabled := range features {
				off := append([]string(nil), features[:i]...)
				off = append(off, features[i+1:]...)
				t.Run(enabled, func(t *testing.T) { compare(t, off...) })
			}
			t.Run("all", func(t *testing.T) { compare(t) })
			if research {
				// Simulate a stale field on the first carry day and a change
				// to the last close. Neither may affect earlier signals.
				for _, n := range []int{60, 120} {
					day := start.AddDate(0, 0, n).Format(time.DateOnly)
					t.Run("change-"+day, func(t *testing.T) {
						const flip = "UPDATE pg_temp.market_bar SET close_price=CASE WHEN close_price=0 THEN open_price ELSE 0 END WHERE stock_code='000002' AND trade_date=$1"
						if _, err := db.ExecContext(t.Context(), flip, day); err != nil {
							t.Fatal(err)
						}
						got := checked(t)
						if _, err := db.ExecContext(t.Context(), flip, day); err != nil {
							t.Fatal(err)
						}
						err := compareTrace(ref, got)
						if err == nil || !strings.Contains(err.Error(), day+" CLOSE>0") || !strings.Contains(err.Error(), "000002") {
							t.Fatalf("missed or premature change to 000002 close on %s: %v", day, err)
						}
					})
				}
			}
		})
	}
}
