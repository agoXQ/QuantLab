//go:build linux

package tests

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"runtime"
	"runtime/debug"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	bt "github.com/agoXQ/QuantLab/app/backtest/application/backtest"
	"github.com/agoXQ/QuantLab/app/backtest/domain/backtestjob"
	btvo "github.com/agoXQ/QuantLab/app/backtest/domain/valueobject"
	btmarket "github.com/agoXQ/QuantLab/app/backtest/infrastructure/marketdata"
	"github.com/agoXQ/QuantLab/app/backtest/infrastructure/matching"
	btpg "github.com/agoXQ/QuantLab/app/backtest/infrastructure/repository/postgres"
	btformula "github.com/agoXQ/QuantLab/app/backtest/infrastructure/strategy"
	formula "github.com/agoXQ/QuantLab/app/formula/application/formula"
	"github.com/agoXQ/QuantLab/app/formula/infrastructure/dataport"
	"github.com/agoXQ/QuantLab/app/formula/infrastructure/evaluator"
	"github.com/agoXQ/QuantLab/app/formula/infrastructure/indicators"
	librarypg "github.com/agoXQ/QuantLab/app/formula/infrastructure/library/postgres"
	vars "github.com/agoXQ/QuantLab/app/formula/infrastructure/variable"
	appmarket "github.com/agoXQ/QuantLab/app/market/application/market"
	"github.com/agoXQ/QuantLab/app/market/domain/calendar"
	"github.com/agoXQ/QuantLab/app/market/domain/dataversion"
	"github.com/agoXQ/QuantLab/app/market/domain/valueobject"
	"github.com/agoXQ/QuantLab/app/market/infrastructure/postgres"
	"github.com/agoXQ/QuantLab/app/market/infrastructure/postgres/accountstore"
	marketingest "github.com/agoXQ/QuantLab/app/market/infrastructure/postgres/market_ingest"
	"github.com/lib/pq"
)

const (
	perfStocks   = 500
	perfDays     = 120
	perfVersion  = "tdx-fixed-sample-v1"
	perfProfile  = "tdx_daily_v1"
	perfApp      = "quantlab_tdx_perf"
	perfBase     = "MA(C,5)>MA(C,20)"
	perfCross    = "D:=HORCALC('GN.基准甲',103,2,0); R:=INSORT('GN.基准乙','基准分值',1,0); B:=INSUM('GN.基准丙','基准分值',1,1); C>D AND R<=150 AND B>0"
	perfOwner    = 71
	perfRSSLimit = 512 << 20
)

func TestPostgres_TDXFixedSamplePerformance(t *testing.T) {
	dsn := os.Getenv("TDX_PERF_TEST_DSN")
	if dsn == "" {
		t.Skip("set TDX_PERF_TEST_DSN to the isolated benchmark database")
	}
	uri, err := url.Parse(dsn)
	if err != nil || uri.Path != "/tdx_perf" {
		t.Fatal("the performance fixture requires a dedicated tdx_perf database")
	}
	q := uri.Query()
	q.Set("application_name", perfApp)
	uri.RawQuery = q.Encode()
	db, err := sql.Open("postgres", uri.String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	db.SetMaxOpenConns(6)
	ctx := context.Background()
	t.Logf("GOMAXPROCS=%d cpu=%s memory=%s", runtime.GOMAXPROCS(0), perfResource("/sys/fs/cgroup/cpu.max"), perfResource("/sys/fs/cgroup/memory.max"))

	count := 10
	if v := os.Getenv("TDX_PERF_SAMPLES"); v != "" {
		count, err = strconv.Atoi(v)
		if err != nil || count < 1 {
			t.Fatal("TDX_PERF_SAMPLES must be positive")
		}
	}

	cfg := backtestjob.DefaultConfig()
	cfg.RebalanceFrequency = btvo.RebalanceDaily
	cfg.ExecutionMode = btvo.ExecutionModeRebalance
	codes, sessions := setupTDXPerformanceFixture(t, ctx, db)
	t.Logf("fixed sample: %d stocks, %d trading days, 3 boards, %d lookback bars, %d measured runs",
		len(codes), len(sessions), cfg.LookbackBars, count)
	bars := postgres.NewMarketBarRepository(db)
	sec := postgres.NewSecurityRepository(db)
	factors := postgres.NewFactorRepository(db)
	versions := postgres.NewDataVersionRepository(db)
	library := librarypg.NewRepository(db)
	port, err := dataport.NewRepository(dataport.RepositoryConfig{
		Bars: bars, Securities: sec, Factors: factors, Versions: versions, Adjustment: valueobject.AdjustmentNone, DailyFieldsDB: db,
	})
	if err != nil {
		t.Fatal(err)
	}
	engine := formula.WithDailyFieldsCapabilities(newService())
	svc := formula.NewEvaluatorServiceWithIndicators(engine, evaluator.New(indicators.NewLibrary(), vars.NewRegistry()), library)
	provider := btmarket.NewFromMarketServiceWithBars(appmarket.NewService(appmarket.Dependencies{
		Bars: bars, Securities: sec, Calendar: postgres.NewCalendarRepository(db), DataVersions: versions, Factors: factors,
	}), bars, valueobject.AdjustmentNone)
	runner := bt.NewService(bt.Dependencies{
		Jobs: btpg.NewJobRepository(db), Orders: btpg.NewOrderRepository(db), Trades: btpg.NewTradeRepository(db),
		Portfolios: btpg.NewPortfolioRepository(db), Reports: btpg.NewReportRepository(db), Explains: btpg.NewExplainRepository(db),
		Executor: btformula.NewFormulaExecutor(svc, port), Matching: matching.NewNextOpenEngine(matching.EngineConfig{}),
		MarketData: provider, MarketVersions: port, DailySnapshots: port, IndicatorVersions: library, AccountSnapshots: port,
	})

	last := sessions[len(sessions)-1].TradeDate
	evaluate := func(ctx context.Context, expr string) error {
		res, err := svc.Evaluate(ctx, formula.EvaluateRequest{Formula: expr, FormulaProfile: perfProfile, OwnerID: perfOwner,
			Universe: codes, AsOfDate: last, LookbackBars: cfg.LookbackBars, DataVersion: perfVersion, DataPort: port})
		if err != nil {
			return err
		}
		if res.Result.Selection == nil || len(res.Result.Selection.StockCodes) == 0 {
			return fmt.Errorf("fixture produced no selection")
		}
		return nil
	}
	createJob := func(ctx context.Context, expr string) (*bt.CreateBacktestResult, error) {
		return runner.Create(ctx, bt.CreateBacktestRequest{UserID: perfOwner, FormulaProfile: perfProfile, Formula: expr,
			Universe: codes, DataVersion: perfVersion, InitialCapital: 1000000, Config: cfg,
			Range: btvo.DateRange{Start: sessions[0].TradeDate, End: last}})
	}
	replay := func(ctx context.Context, expr string) error {
		created, err := createJob(ctx, expr)
		if err != nil {
			return err
		}
		res, err := runner.Run(ctx, created.Job.ID)
		if err != nil {
			return err
		}
		if res.Job.Status != btvo.JobStatusCompleted || len(res.Snapshots) != perfDays || res.Report == nil || res.Report.TradeCount == 0 {
			return fmt.Errorf("incomplete fixture replay: status=%s snapshots=%d report=%t", res.Job.Status, len(res.Snapshots), res.Report != nil)
		}
		return nil
	}
	for _, scenario := range []struct {
		name   string
		expr   string
		budget time.Duration
		run    func(context.Context, string) error
	}{
		{"base-day", perfBase, 3 * time.Second, evaluate},
		{"cross-day", perfCross, 3 * time.Second, evaluate},
		{"base-replay", perfBase, 90 * time.Second, replay},
		{"cross-replay", perfCross, 90 * time.Second, replay},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			measureTDXPerformance(t, db, count, scenario.budget, func(ctx context.Context) error {
				return scenario.run(ctx, scenario.expr)
			})
		})
	}

	t.Run("cancel", func(t *testing.T) {
		created, err := createJob(ctx, perfCross)
		if err != nil {
			t.Fatal(err)
		}
		lock, err := db.BeginTx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		defer lock.Rollback()
		if _, err := lock.ExecContext(ctx, "LOCK TABLE market_ingest.daily_revision_row IN ACCESS EXCLUSIVE MODE"); err != nil {
			t.Fatal(err)
		}
		runCtx, stop := context.WithCancel(ctx)
		defer stop()
		done := make(chan error, 1)
		go func() { _, err := runner.Run(runCtx, created.Job.ID); done <- err }()
		for deadline := time.Now().Add(5 * time.Second); ; {
			if blockedPerformanceQuery(t, db) {
				break
			}
			if time.Now().After(deadline) {
				t.Fatal("replay did not reach the held PostgreSQL query")
			}
			time.Sleep(5 * time.Millisecond)
		}
		start := time.Now()
		cancelCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
		defer cancel()
		if _, err := runner.Cancel(cancelCtx, created.Job.ID, "fixed-sample cancellation"); err != nil {
			t.Fatal(err)
		}
		select {
		case err := <-done:
			if err == nil {
				t.Fatal("cancelled worker returned success")
			}
		case <-cancelCtx.Done():
			t.Fatal("worker still running two seconds after cancellation")
		}
		for blockedPerformanceQuery(t, db) && cancelCtx.Err() == nil {
			time.Sleep(2 * time.Millisecond)
		}
		delay := time.Since(start)
		job, err := runner.Get(ctx, created.Job.ID)
		if err != nil || job.Status != btvo.JobStatusCancelled || delay > 2*time.Second || blockedPerformanceQuery(t, db) {
			t.Fatalf("cancel did not clear worker and SQL before releasing the lock: %s (%v)", delay, err)
		}
		t.Logf("cancel worker and PostgreSQL query: %s, lock still held", delay)
	})
}

func setupTDXPerformanceFixture(t *testing.T, ctx context.Context, db *sql.DB) ([]string, []calendar.TradingDay) {
	t.Helper()
	for _, ensure := range []func(context.Context, *sql.DB) error{postgres.EnsureSchema, btpg.EnsureSchema, librarypg.EnsureSchema, accountstore.EnsureSchema} {
		if err := ensure(ctx, db); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.ExecContext(ctx, "CREATE EXTENSION IF NOT EXISTS pg_stat_statements"); err != nil {
		t.Fatal(err)
	}
	var sessions []calendar.TradingDay
	for day := time.Date(2025, 3, 3, 0, 0, 0, 0, time.UTC); len(sessions) < perfDays; day = day.AddDate(0, 0, 1) {
		if day.Weekday() >= time.Monday && day.Weekday() <= time.Friday {
			sessions = append(sessions, calendar.TradingDay{TradeDate: day, IsOpen: true})
		}
	}
	codes := make([]string, perfStocks)
	for i := range codes {
		codes[i] = fmt.Sprintf("%06d", 1000+i)
	}
	var existing int
	if err := db.QueryRowContext(ctx, "SELECT count(*) FROM market_bar WHERE data_version=$1", perfVersion).Scan(&existing); err != nil {
		t.Fatal(err)
	}
	if existing == perfStocks*perfDays {
		var n int
		if err := db.QueryRowContext(ctx, "SELECT count(*) FROM market_ingest.daily_revision WHERE dataset='tdx_member'").Scan(&n); err != nil || n != perfDays {
			t.Fatalf("fixture is incomplete (%d board batches), recreate the benchmark database", n)
		}
		return codes, sessions
	}
	if existing != 0 {
		t.Fatal("recreate the incomplete benchmark database")
	}
	if err := postgres.NewCalendarRepository(db).BulkUpsert(ctx, sessions); err != nil {
		t.Fatal(err)
	}
	if err := postgres.NewDataVersionRepository(db).Create(ctx, &dataversion.DataVersion{Version: perfVersion, CreatedAt: sessions[0].TradeDate}); err != nil {
		t.Fatal(err)
	}
	days := make([]string, len(sessions))
	for i, day := range sessions {
		days[i] = day.TradeDate.Format(time.DateOnly)
	}
	if _, err := db.ExecContext(ctx, `
		INSERT INTO security(stock_code, stock_name, market, exchange, asset_type, status, listing_date)
		SELECT code, code, 'CN', 'SZSE', 'STOCK', 'LISTED', $2::date FROM unnest($1::text[]) code`, pq.Array(codes), days[0]); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `
		INSERT INTO market_bar(stock_code,trade_date,period,open_price,high_price,low_price,close_price,volume,amount,adj_factor,data_version)
		SELECT s.code,d.day,'day', p,p+0.2,p-0.2,p,100000,100000*p,1,$3
		FROM unnest($1::text[]) WITH ORDINALITY s(code,i) CROSS JOIN unnest($2::date[]) WITH ORDINALITY d(day,j)
		CROSS JOIN LATERAL (SELECT 10+(s.i%30)*0.25+d.j*0.025+((s.i+d.j*7)%23)*0.05 AS p) price`,
		pq.Array(codes), pq.Array(days), perfVersion); err != nil {
		t.Fatal(err)
	}
	store, err := marketingest.Open(ctx, db, marketingest.DailySource)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	var boards, members, metrics []map[string]any
	for _, board := range []struct {
		code, name string
		first, end int
	}{{"880111.TDX", "基准甲", 0, 350}, {"880112.TDX", "基准乙", 100, 450}, {"880113.TDX", "基准丙", 150, 500}} {
		boards = append(boards, map[string]any{"ts_code": board.code, "name": board.name, "idx_type": "概念板块", "idx_count": board.end - board.first})
		for _, code := range codes[board.first:board.end] {
			members = append(members, map[string]any{"ts_code": board.code, "con_code": code + ".SZ"})
		}
	}
	for i, code := range codes {
		metrics = append(metrics, map[string]any{"ts_code": code + ".SZ", "total_share": 100000 + i*50})
	}
	for _, day := range sessions {
		for _, dataset := range []struct {
			name string
			rows []map[string]any
		}{{"tdx_index", boards}, {"tdx_member", members}, {"daily_basic", metrics}} {
			if err := store.SaveWithVisibility(ctx, dataset.name, day.TradeDate, day.TradeDate.Add(9*time.Hour), dataset.rows); err != nil {
				t.Fatal(err)
			}
		}
	}
	saveIndicator(t, librarypg.NewRepository(db), perfOwner, "基准分值", "分值:MA(C,5)", false, sessions[0].TradeDate)
	if _, err := db.ExecContext(ctx, "ANALYZE"); err != nil {
		t.Fatal(err)
	}
	return codes, sessions
}

type tdxPerfSample struct {
	Milliseconds int64          `json:"milliseconds"`
	RSSDeltaMiB  float64        `json:"rss_delta_mib"`
	RSSPeakMiB   float64        `json:"rss_peak_mib"`
	SQL          map[string]int `json:"sql"`
}

func measureTDXPerformance(t *testing.T, db *sql.DB, count int, budget time.Duration, run func(context.Context) error) {
	t.Helper()
	invoke := func() error {
		ctx, cancel := context.WithTimeout(context.Background(), budget+30*time.Second)
		defer cancel()
		return run(ctx)
	}
	debug.FreeOSMemory()
	warmElapsed, warmBase, warmPeak, err := observeTDXPerformance(t, invoke)
	if err != nil {
		t.Fatalf("warmup after %s: %v", warmElapsed, err)
	}
	maxRSS := warmPeak - warmBase
	t.Logf("warmup elapsed=%s base_rss=%.2f MiB peak_rss=%.2f MiB", warmElapsed, asMiB(warmBase), asMiB(warmPeak))
	var durations []time.Duration
	for i := 0; i < count; i++ {
		runtime.GC()
		if _, err := db.Exec("SELECT pg_stat_statements_reset()"); err != nil {
			t.Fatal(err)
		}
		elapsed, baseline, peak, err := observeTDXPerformance(t, invoke)
		if err != nil {
			t.Fatalf("sample %d after %.3fs: %v", i+1, elapsed.Seconds(), err)
		}
		delta := peak - baseline
		durations = append(durations, elapsed)
		maxRSS = max(maxRSS, delta)
		sample, _ := json.Marshal(tdxPerfSample{elapsed.Milliseconds(), asMiB(delta), asMiB(peak), performanceSQL(t, db)})
		t.Logf("sample %02d %s", i+1, sample)
	}
	slices.Sort(durations)
	p95 := durations[(95*len(durations)+99)/100-1]
	t.Logf("summary p50=%s p95=%s max_incremental_rss=%.2f MiB", durations[(len(durations)-1)/2], p95, asMiB(maxRSS))
	if p95 > budget || maxRSS > perfRSSLimit {
		t.Errorf("exceeded performance budget: latency %s/%s, incremental RSS %.2f/512 MiB", p95, budget, asMiB(maxRSS))
	}
}

func observeTDXPerformance(t *testing.T, run func() error) (time.Duration, uint64, uint64, error) {
	t.Helper()
	baseline := processRSS(t)
	done, peak := make(chan struct{}), make(chan uint64, 1)
	go func() {
		ticker := time.NewTicker(10 * time.Millisecond)
		defer ticker.Stop()
		maxBytes := baseline
		for {
			select {
			case <-ticker.C:
				maxBytes = max(maxBytes, processRSS(t))
			case <-done:
				peak <- max(maxBytes, processRSS(t))
				return
			}
		}
	}()
	start := time.Now()
	err := run()
	elapsed := time.Since(start)
	close(done)
	return elapsed, baseline, <-peak, err
}

func asMiB(bytes uint64) float64 {
	return float64(bytes) / (1 << 20)
}

func perfResource(path string) string {
	b, _ := os.ReadFile(path)
	return strings.TrimSpace(string(b))
}

func processRSS(t *testing.T) uint64 {
	t.Helper()
	fields := strings.Fields(perfResource("/proc/self/statm"))
	if len(fields) < 2 {
		t.Error("process RSS unavailable")
		return 0
	}
	pages, err := strconv.ParseUint(fields[1], 10, 64)
	if err != nil {
		t.Error(err)
	}
	return pages * uint64(os.Getpagesize())
}

func performanceSQL(t *testing.T, db *sql.DB) map[string]int {
	t.Helper()
	rows, err := db.Query("SELECT query, calls FROM pg_stat_statements WHERE dbid=(SELECT oid FROM pg_database WHERE datname=current_database())")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	counts := map[string]int{}
	for rows.Next() {
		var query string
		var calls int
		if err := rows.Scan(&query, &calls); err != nil {
			t.Fatal(err)
		}
		lower := strings.ToLower(strings.TrimSpace(query))
		if strings.HasPrefix(lower, "select pg_stat_statements_reset") {
			continue
		}
		counts["statements"] += calls
		if strings.HasPrefix(lower, "select") || strings.HasPrefix(lower, "with") {
			counts["reads"] += calls
		}
		switch {
		case strings.Contains(lower, "board_names as materialized"):
			counts["boards"] += calls
		case strings.Contains(lower, "with points as"):
			counts["weights"] += calls
		case strings.Contains(lower, "from market_bar"):
			counts["bars"] += calls
		case strings.Contains(lower, "from saved_formula"):
			counts["formula_library"] += calls
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return counts
}

func blockedPerformanceQuery(t *testing.T, db *sql.DB) bool {
	t.Helper()
	var pending bool
	err := db.QueryRow(`
		SELECT EXISTS(SELECT 1 FROM pg_stat_activity
		WHERE application_name=$1 AND wait_event_type='Lock' AND query LIKE '%board_names AS MATERIALIZED%')`, perfApp).Scan(&pending)
	if err != nil {
		t.Fatal(err)
	}
	return pending
}
