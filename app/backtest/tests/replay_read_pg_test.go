//go:build integration

package tests

import (
	"database/sql"
	"fmt"
	"os"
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
	mp "github.com/agoXQ/QuantLab/app/market/pb"
	"github.com/agoXQ/QuantLab/pkg/replaymetrics"
	"github.com/agoXQ/QuantLab/pkg/tradingplan"
)

// Only the source order or projection changes. Use the real Prepare, Build,
// publication and execution paths, comparing every signal before the report.
func TestReadPathTradingTrace(t *testing.T) {
	dsn := os.Getenv("QL_TEST_PG")
	if dsn == "" {
		t.Skip("set QL_TEST_PG for the isolated read comparison")
	}
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	_, err = db.Exec(`
 CREATE TEMP TABLE security(id bigint,stock_code varchar(32) UNIQUE,listing_date date,delisting_date date,exchange text);
 CREATE TEMP TABLE trading_calendar(trade_date date PRIMARY KEY,is_open bool);
 CREATE TEMP TABLE market_bar(stock_code varchar(32),trade_date date,period varchar(8),open_price numeric(20,6),
 high_price numeric(20,6),low_price numeric(20,6),close_price numeric(20,6),volume bigint,amount numeric(20,4),
 adj_factor numeric(20,6),data_version varchar(32),UNIQUE(stock_code,trade_date,period,data_version));
 CREATE TEMP TABLE replay_block(digest text PRIMARY KEY,payload bytea NOT NULL);
 CREATE TEMP TABLE replay_manifest(snapshot_id text PRIMARY KEY,owner_id bigint,manifest bytea,state text DEFAULT 'ready');
 CREATE TEMP TABLE replay_part(snapshot_id text,digest text,PRIMARY KEY(snapshot_id,digest));
 CREATE TEMP TABLE replay_ref(kind text,subject_id text,snapshot_id text);
 INSERT INTO security SELECT i,lpad(i::text,6,'0'),null,null,'SZSE' FROM generate_series(1,1000)i;
 INSERT INTO trading_calendar SELECT date '2024-01-01'+n,true FROM generate_series(-60,119)n;
 INSERT INTO market_bar SELECT stock_code,trade_date,'day',p,p+1,p-1,p,1000000,p*1000000,1,'fixture'
 FROM security CROSS JOIN trading_calendar CROSS JOIN LATERAL
 (SELECT (1500+id%20*50+(id+(trade_date-date '2023-01-01'))%33*10)::numeric/100 AS p) x
 ORDER BY (trade_date-date '2023-01-01')%7,trade_date DESC,stock_code;
 ANALYZE market_bar`)
	must(err)
	pool := make([]string, 1000)
	for i := range pool {
		pool[i] = fmt.Sprintf("%06d", i+1)
	}
	start := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
	store := frozen.Store{DB: db}
	provider := adapter.NewFromMarketServiceWithBars(market.NewService(market.Dependencies{Calendar: pg.NewCalendarRepository(db)}), pg.NewMarketBarRepository(db), "none")
	run := func(research bool, variant string) *runTrace {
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
		plan := &tradingplan.Plan{Version: 2, EntryMode: "direct", PositionMode: "equal", ExitMode: "clear", MaxPositions: 10, BuySteps: []*tradingplan.Step{{Ratio: 1}}}
		req := app.CreateBacktestRequest{UserID: 1, InitialCapital: 1e6, Formula: "CLOSE>0", FormulaProfile: "tdx_daily_v1", Universe: pool,
			Range: vo.DateRange{Start: start, End: start.AddDate(0, 0, 119)}, DataVersion: "fixture",
			Config: job.Config{LookbackBars: 60, SellRule: "MA(CLOSE,5)<MA(CLOSE,60)", TradingPlan: plan}}
		ctx, c := replaymetrics.Observe(t.Context())
		switch variant {
		case "old":
			ctx = replaymetrics.Without(ctx, "daily", "packed", "opening")
		case "raw":
			ctx = replaymetrics.WithTrial(ctx, "raw")
		case "copy":
			ctx = replaymetrics.Without(ctx, "fill")
		}
		created, err := svc.Create(ctx, req)
		must(err)
		j := created.Job
		if research {
			j.Generation = 1
			q := &mp.CoverageRequest{Codes: j.Universe, Start: start.Format(time.DateOnly), End: req.Range.End.Format(time.DateOnly), Warmup: 60, DataVersion: j.DataVersion}
			tx, err := db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
			must(err)
			defer tx.Rollback()
			p, err := frozen.Prepare(ctx, db, tx, q, true)
			must(err)
			defer p.Close()
			if !p.Coverage.Ready {
				t.Fatal(p.Coverage.Reason)
			}
			j.Config.CoverageDigest = p.Coverage.Fingerprint
			j.Config.WarmupStart = p.Coverage.WarmupStart
			j.Config.Sessions = p.Coverage.SessionsProof
			must(p.Build(ctx, j))
			must(tx.Commit())
			dst, err := db.BeginTx(ctx, nil)
			must(err)
			defer dst.Rollback()
			must(p.Publish(ctx, dst, j, variant))
			must(dst.Commit())
			p.Close()
			must(f.deps.Jobs.Update(ctx, j))
		}
		result, err := svc.Run(ctx, j.ID)
		must(err)
		logs, err := svc.GetExplanations(ctx, j.ID, 120)
		must(err)
		counters := c.Snapshot()
		if len(logs) != 120 || len(result.Snapshots) != 120 || len(result.Trades) == 0 || counters["ma_points"] == 0 {
			t.Fatalf("incomplete V2 trace %v", counters)
		}
		if research {
			path := variant
			if path == "old" {
				path = "legacy"
			}
			if counters["source_path_"+path] != 1 || counters["source_completed"] != 1 || counters["stage_file_live_bytes"] != 0 || counters["source_rows"] != 180000 {
				t.Fatalf("wrong source %s: %v", path, counters)
			}
		} else if variant != "old" && (counters["ordinary_streams"] != 16 || (variant == "direct") != (counters["ordinary_filled"] == 16)) {
			t.Fatalf("wrong stream %s: %v", variant, counters)
		}
		return &runTrace{RunResult: result, Logs: logs, Rows: obs.rows, Counters: counters}
	}
	for _, research := range []bool{false, true} {
		variants := []string{"copy", "direct"}
		if research {
			variants = []string{"packed", "raw"}
		}
		ref := run(research, "old")
		for _, v := range variants {
			got := run(research, v)
			must(compareTrace(ref, got))
			for _, k := range []string{"index_rows", "ma_points", "converted_bars"} {
				if got.Counters[k] != ref.Counters[k] {
					t.Fatalf("%s: %s changed", v, k)
				}
			}
			if research && ref.Job.Config.SnapshotID != got.Job.Config.SnapshotID {
				t.Fatal("block or evidence mismatch")
			}
		}
	}
}
