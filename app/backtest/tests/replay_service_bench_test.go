//go:build integration && replaybench && (darwin || linux)

package tests

import (
	"bufio"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"os"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	app "github.com/agoXQ/QuantLab/app/backtest/application/backtest"
	"github.com/agoXQ/QuantLab/app/backtest/domain/security"
	"github.com/agoXQ/QuantLab/app/backtest/domain/strategysync"
	frozen "github.com/agoXQ/QuantLab/app/backtest/infrastructure/frozen"
	"github.com/agoXQ/QuantLab/app/backtest/infrastructure/marketdata"
	"github.com/agoXQ/QuantLab/app/backtest/infrastructure/matching"
	queue "github.com/agoXQ/QuantLab/app/backtest/infrastructure/queue/memory"
	pg "github.com/agoXQ/QuantLab/app/backtest/infrastructure/repository/postgres"
	"github.com/agoXQ/QuantLab/app/backtest/internal/server"
	"github.com/agoXQ/QuantLab/app/backtest/internal/svc"
	bt "github.com/agoXQ/QuantLab/app/backtest/pb"
	marketapp "github.com/agoXQ/QuantLab/app/market/application/market"
	vo "github.com/agoXQ/QuantLab/app/market/domain/valueobject"
	market "github.com/agoXQ/QuantLab/app/market/infrastructure/postgres"
	"github.com/agoXQ/QuantLab/app/mcp/infrastructure/oauth"
	"github.com/agoXQ/QuantLab/app/mcp/interfaces/transport"
	"github.com/agoXQ/QuantLab/pkg/replaymetrics"
	"github.com/google/uuid"
	"github.com/lib/pq"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"
)

const (
	benchStart = "2024-04-01"
	benchEnd   = "2024-04-12"
	benchCodes = 16
	benchOwner = 919
)

type serviceSource struct{ researchSource }

func (serviceSource) Resolve(ctx context.Context, sid, vid int64) (*strategysync.StrategySnapshot, error) {
	return &strategysync.StrategySnapshot{StrategyID: sid, VersionID: vid, AuthorID: benchOwner,
		FormulaText: fmt.Sprintf("MA(CLOSE,5)>%d", sid+7), FormulaProfile: "tdx_daily_v1"}, nil
}

type serviceBench struct {
	store    oauth.Store
	mcp      *mcp.ClientSession
	mu       sync.Mutex
	observed []*replaymetrics.Counter
	db       *sql.DB
	client   bt.BacktestServiceClient
	engine   app.Service
	queue    *queue.Queue
}

func newServiceBench(t *testing.T) *serviceBench {
	t.Helper()
	t.Setenv("MCP_SAVE_SECRET", strings.Repeat("m", 32))
	t.Setenv("MCP_BACKTEST_SECRET", strings.Repeat("s", 32))
	// researchDB migrates on connect. Fail closed before it can write.
	dsn := os.Getenv("MCP_TEST_DSN")
	if dsn == "" {
		t.Fatal("provide a new, empty MCP_TEST_DSN per worker")
	}
	probe, err := sql.Open("postgres", dsn)
	check(t, err)
	var nonempty bool
	err = probe.QueryRowContext(t.Context(), `SELECT EXISTS (
		SELECT FROM pg_catalog.pg_class c JOIN pg_catalog.pg_namespace n ON n.oid=c.relnamespace
		WHERE n.nspname NOT LIKE 'pg\_%' AND n.nspname<>'information_schema')`).Scan(&nonempty)
	check(t, probe.Close())
	check(t, err)
	if nonempty {
		t.Fatal("refusing to migrate a nonempty database")
	}
	db := researchDB(t)
	check(t, market.EnsureSchema(t.Context(), db))
	_, err = db.Exec(`INSERT INTO security(stock_code,listing_date)
        SELECT lpad(i::text,6,'0'),'2023-01-01' FROM generate_series(1,$1::int) i`, benchCodes)
	check(t, err)
	_, err = db.Exec(`INSERT INTO trading_calendar SELECT d,true,now() FROM generate_series('2024-01-01'::date,'2024-04-12'::date,'1 day') d;
        INSERT INTO market_bar(stock_code,trade_date,period,open_price,high_price,low_price,close_price,volume,data_version)
        SELECT stock_code, trade_date, 'day', p, p+1, p-1, p, 1000000, 'price-test'
        FROM security CROSS JOIN trading_calendar CROSS JOIN LATERAL
        (SELECT 10 + stock_code::int%5 + (trade_date-'2024-01-01'::date)%7 * 0.1 AS p) prices`)
	check(t, err)
	codes := make([]string, benchCodes)
	for i := range codes {
		codes[i] = fmt.Sprintf("%06d", i+1)
	}
	return wireServiceBench(t, db, codes, serviceSource{}, "pre")
}

type benchSource interface {
	Resolve(context.Context, int64, int64) (*strategysync.StrategySnapshot, error)
	LatestDataVersion(context.Context) (string, error)
}

func wireServiceBench(t *testing.T, db *sql.DB, codes []string, src benchSource, adjustment string) *serviceBench {
	q := queue.New(8)
	data := marketdata.NewFromMarketServiceWithBars(marketapp.NewService(marketapp.Dependencies{
		Calendar: market.NewCalendarRepository(db)}), market.NewMarketBarRepository(db), vo.Adjustment(adjustment))
	engine := app.NewService(app.Dependencies{
		VerifyCoverage: svc.VerifyCoverage(db, adjustment, db), OpenFrozen: (frozen.Store{DB: db}).Open,
		Jobs: pg.NewJobRepository(db), Orders: pg.NewOrderRepository(db), Trades: pg.NewTradeRepository(db),
		Portfolios: pg.NewPortfolioRepository(db), Reports: pg.NewReportRepository(db),
		Explains: pg.NewExplainRepository(db), Executor: newFixture(t).executor,
		Matching: matching.NewNextOpenEngine(matching.EngineConfig{}), Queue: q,
		MarketData: data, MarketVersions: src, Securities: security.StaticSource{Codes: codes},
	})
	b := &serviceBench{db: db, queue: q, engine: engine}
	l := bufconn.Listen(1 << 20)
	g := grpc.NewServer(grpc.UnaryInterceptor(b.unary), grpc.StreamInterceptor(b.stream))
	sc := &svc.ServiceContext{
		Queue: q, DB: db, MarketDataDB: db, StrategyResolver: src, BacktestSvc: engine}
	sc.Config.MarketData.Adjustment = adjustment
	bt.RegisterBacktestServiceServer(g, server.NewBacktestServiceServer(sc))
	go g.Serve(l)
	t.Cleanup(g.Stop)
	conn, err := grpc.NewClient("passthrough:///local", grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return l.DialContext(ctx) }))
	check(t, err)
	t.Cleanup(func() { conn.Close() })
	b.client = bt.NewBacktestServiceClient(conn)
	if os.Getenv("REPLAY_WORKLOAD") != "ordinary" {
		b.connect(t)
	}
	return b
}

// TestReplayServiceBench exercises a small synthetic fixture only. Both versions
// use this build. "base" emulates a unary-only peer to check protocol fallback.
func TestReplayServiceBench(t *testing.T) {
	w, version, state := os.Getenv("REPLAY_WORKLOAD"), os.Getenv("REPLAY_VERSION"), os.Getenv("REPLAY_STATE")
	if w != "ordinary" && w != "research" && w != "batch" || version != "candidate" && version != "base" || state != "warm" && state != "cold" {
		t.Skip("select an explicit diagnostic workload, version and state")
	}
	path, err := os.Executable()
	check(t, err)
	f, err := os.Open(path)
	check(t, err)
	h := sha256.New()
	_, err = io.Copy(h, f)
	check(t, err)
	check(t, f.Close())
	process := uuid.NewString()
	b := newServiceBench(t)
	in := bufio.NewScanner(os.Stdin)
	rounds := 0
	for in.Scan() {
		var pair, order int
		_, err := fmt.Sscan(in.Text(), &pair, &order)
		check(t, err)
		if (state == "cold" && rounds != 0) || (state == "warm" && rounds == 0 && (pair != 0 || order != 0)) {
			t.Fatal("cold runs must restart, warm runs must start with 0 0")
		}
		rounds++
		sample := benchJSON{
			"profile": "diagnostic", "version": version, "state": state, "workload": w, "workload_size": benchCodes,
			"start": benchStart, "end": benchEnd, "pair": pair, "order": order, "process": process,
			"binary_sha256": fmt.Sprintf("%x", h.Sum(nil)), "failures": []string{},
		}
		b.measure(t, w, sample)
		row, err := json.Marshal(sample)
		check(t, err)
		fmt.Printf("REPLAY_SAMPLE %s\n", row)
	}
	check(t, in.Err())
	if rounds == 0 {
		t.Fatal("expected pair and order on stdin")
	}
}

type benchJSON = map[string]any

type observedStream struct {
	grpc.ServerStream
	ctx context.Context
}

func (s observedStream) Context() context.Context { return s.ctx }

func (b *serviceBench) observe(ctx context.Context, method string) context.Context {
	if features := os.Getenv("REPLAY_BENCH_WITHOUT"); features != "" {
		ctx = replaymetrics.Without(ctx, strings.Split(features, ",")...)
	}
	ctx, c := replaymetrics.Observe(ctx)
	b.mu.Lock()
	b.observed = append(b.observed, c)
	b.mu.Unlock()
	if method != "" {
		replaymetrics.Add(ctx, method, 1)
	}
	return ctx
}

func (b *serviceBench) unary(ctx context.Context, r any, i *grpc.UnaryServerInfo, next grpc.UnaryHandler) (any, error) {
	if i.FullMethod == bt.BacktestService_Preflight_FullMethodName {
		ctx = b.observe(ctx, "unary_preflights")
	}
	return next(ctx, r)
}

func (b *serviceBench) stream(srv any, ss grpc.ServerStream, i *grpc.StreamServerInfo, next grpc.StreamHandler) error {
	if i.FullMethod != bt.BacktestService_PreflightBatch_FullMethodName {
		return next(srv, ss)
	}
	if os.Getenv("REPLAY_VERSION") == "base" {
		return status.Error(codes.Unimplemented, "unary-only peer")
	}
	return next(srv, observedStream{ss, b.observe(ss.Context(), "batch_preflights")})
}

func (b *serviceBench) connect(t *testing.T) {
	s, p := setupBudget(t, b.db, benchOwner, 1000)
	b.store = s
	a, z := mcp.NewInMemoryTransports()
	serverSession, err := transport.ResearchServer(transport.Access{Backtest: b.client, Owner: benchOwner, Active: true,
		Principal: p, Granted: p.Scopes, Entitled: p.Scopes, Store: &b.store, Origin: "https://ql.example", Secret: s.Secret}).Connect(t.Context(), a, nil)
	check(t, err)
	t.Cleanup(func() { serverSession.Close() })
	b.mcp, err = mcp.NewClient(&mcp.Implementation{Name: "diagnostic", Version: "1"}, nil).Connect(t.Context(), z, nil)
	check(t, err)
	t.Cleanup(func() { b.mcp.Close() })
}

func (b *serviceBench) call(t *testing.T, ctx context.Context, name string, in benchJSON) benchJSON {
	t.Helper()
	r, err := b.mcp.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: in})
	check(t, err)
	if r.IsError {
		t.Fatal(name, r.StructuredContent)
	}
	return r.StructuredContent.(benchJSON)
}

func (b *serviceBench) previews(t *testing.T, ctx context.Context, n int) []benchJSON {
	queries := make([]benchJSON, n)
	results := make([]benchJSON, n)
	var pending []int
	for i := range queries {
		queries[i] = benchJSON{"strategy_id": fmt.Sprint(i + 1), "version_id": "2", "start": benchStart, "end": benchEnd, "options": benchJSON{}}
		pending = append(pending, i)
	}
	for len(pending) > 0 {
		var items []any
		if n == 1 {
			items = []any{b.call(t, ctx, "backtest_preview", queries[0])}
		} else {
			var subset []benchJSON
			for _, i := range pending {
				subset = append(subset, queries[i])
			}
			items = b.call(t, ctx, "backtest_batch_preview", benchJSON{"previews": subset})["items"].([]any)
		}
		if len(items) != len(pending) {
			t.Fatal("incomplete preview response")
		}
		var next []int
		for j, i := range pending {
			v := items[j].(benchJSON)
			if v["reason"] == "PREFLIGHT_PENDING" {
				queries[i]["options"].(benchJSON)["preflight_id"] = v["preflight_id"]
				next = append(next, i)
			} else if v["can_submit"] != true {
				t.Fatal("preview rejected", i, v)
			} else {
				results[i] = v
			}
		}
		pending = next
		if len(pending) > 0 {
			time.Sleep(2 * time.Second)
		}
	}
	return results
}

func (b *serviceBench) submit(t *testing.T, ctx context.Context, previews []benchJSON) ([]string, []int64) {
	ops := make([]string, len(previews))
	ids := make([]int64, len(previews))
	var runs []benchJSON
	for i, v := range previews {
		ops[i] = uuid.NewString()
		runs = append(runs, benchJSON{"preview_id": v["preview_id"], "digest": v["digest"], "operation_id": ops[i]})
	}
	if len(runs) == 1 {
		if r := b.call(t, ctx, "backtest_run", runs[0]); r["state"] != "accepted" {
			t.Fatal(r)
		}
	} else {
		items := b.call(t, ctx, "backtest_batch_run", benchJSON{"runs": runs})["items"].([]any)
		if len(items) != len(runs) {
			t.Fatal("incomplete submission")
		}
		for _, item := range items {
			if item.(benchJSON)["state"] != "accepted" {
				t.Fatal(item)
			}
		}
	}
	for range runs {
		check(t, transport.DispatchCompute(ctx, b.store, b.client))
	}
	for i, op := range ops {
		check(t, b.db.QueryRowContext(ctx, "SELECT job_id FROM mcp.operations WHERE operation_id=$1 AND owner_id=$2", op, benchOwner).Scan(&ids[i]))
	}
	return ops, ids
}

// A single worker drains the real queues. Keep preparation and report reads
// inside the elapsed timer, and post-run evidence/retention queries outside it.
func (b *serviceBench) measure(t *testing.T, work string, row benchJSON) {
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Minute)
	defer cancel()
	ctx = b.observe(ctx, "")
	before := b.storage(t, ctx)
	stages := map[string]int64{"preload": 0, "preparation": 0, "queue": 0, "readable": 0}
	var startMem, endMem runtime.MemStats
	var ops []string
	var ids []int64
	n := 1
	if work == "batch" {
		n = 5
	}
	runtime.ReadMemStats(&startMem)
	start := time.Now()
	if work == "ordinary" {
		ctx = metadata.AppendToOutgoingContext(ctx, "x-user-id", fmt.Sprint(benchOwner))
		j, err := b.client.CreateBacktest(ctx, &bt.CreateBacktestRequest{StrategyId: 1, VersionId: 2, StartDate: benchStart, EndDate: benchEnd})
		check(t, err)
		ids = []int64{j.JobId}
		ops = []string{fmt.Sprintf("%s/%d", row["process"], j.JobId)}
	} else {
		ready := b.previews(t, ctx, n)
		stages["preparation"] = time.Since(start).Nanoseconds()
		ops, ids = b.submit(t, ctx, ready)
	}
	pending := map[int64]bool{}
	for _, id := range ids {
		pending[id] = true
	}
	reports := 0
	repo := pg.NewJobRepository(b.db)
	for range n {
		queued := time.Now()
		var id int64
		if work == "ordinary" {
			next, err := b.queue.Dequeue(ctx)
			check(t, err)
			id = next.ID
		} else {
			next, err := repo.NextDelivery(ctx)
			check(t, err)
			id = next
		}
		if !pending[id] {
			t.Fatal("unexpected or duplicate job", id)
		}
		delete(pending, id)
		stages["queue"] += time.Since(queued).Nanoseconds()
		check(t, b.engine.RunQueued(ctx, id))
		read := time.Now()
		if work == "ordinary" {
			report, err := b.client.GetReport(ctx, &bt.GetReportRequest{JobId: id})
			check(t, err)
			if report.GetReport().GetJobId() != id || len(report.GetReport().GetEquityCurve()) == 0 {
				t.Fatalf("accepted job %d did not produce a readable report", id)
			}
		} else {
			result := b.call(t, ctx, "backtest_report", benchJSON{"job_id": fmt.Sprint(id)})
			if result["job_id"] != fmt.Sprint(id) {
				t.Fatal("report unavailable", result)
			}
		}
		stages["readable"] += time.Since(read).Nanoseconds()
		reports++
	}
	row["elapsed_ns"] = time.Since(start).Nanoseconds()
	runtime.ReadMemStats(&endMem)
	var usage syscall.Rusage
	check(t, syscall.Getrusage(syscall.RUSAGE_SELF, &usage))
	rss := usage.Maxrss
	if runtime.GOOS == "linux" {
		rss *= 1024
	}
	row["allocated_bytes"], row["rss_bytes"] = endMem.TotalAlloc-startMem.TotalAlloc, rss
	if work != "ordinary" {
		for range ids {
			check(t, transport.ReconcileTerminal(ctx, b.store, b.client))
		}
	}
	var charges int
	check(t, b.db.QueryRowContext(ctx, `SELECT count(*) FROM mcp.usage_ledger WHERE job_id=ANY($1) AND state='consumed'`, pq.Array(ids)).Scan(&charges))
	expected := len(ids)
	if work == "ordinary" {
		expected = 0
	}
	if charges != expected {
		t.Fatalf("charged %d, expected %d", charges, expected)
	}
	row["submitted"], row["operation_ids"], row["reports"], row["duplicate_charges"] = len(ids), ops, reports, charges-expected
	c := b.counters()
	completed := b.storage(t, ctx)
	c["persisted_bytes"] = completed.total() - before.total()
	for _, id := range ids {
		job, err := repo.Get(ctx, id)
		check(t, err)
		if job.Config.Execution == nil || job.Config.Execution.Stage != "COMPLETED" {
			t.Fatal("missing terminal trace", id)
		}
		d := job.Config.Execution.Duration
		stages["load"] += d["LOADING_DATA"]
		stages["verify"] += d["PRE_RUN_VERIFICATION"] + d["POST_RUN_VERIFICATION"]
		stages["evaluate"] += d["COMPUTING"]
		stages["match"] += d["MATCHING"]
		stages["persist"] += d["PERSISTING"]
	}
	// A warm repeat can serve all signals from the worker cache.
	first := row["state"] == "cold" || row["pair"] == 0
	if first && c["ma_points"] == 0 || reports != n || len(pending) != 0 {
		t.Fatal("incomplete worker trace", c)
	}
	serviceDigests(t, ctx, b.db, ids, row)
	check(t, (frozen.Store{DB: b.db}).Collect(ctx))
	after := b.storage(t, ctx)
	c["raw_retained"] = after["raw"]
	if work != "ordinary" && os.Getenv("REPLAY_VERSION") == "candidate" && c["raw_retained"] != 0 {
		t.Fatal("retained raw input", after)
	}
	row["storage"] = benchJSON{"before": before, "completed": completed, "after": after}
	row["counters"], row["stages"], row["ok"] = c, stages, true
}

func (b *serviceBench) counters() map[string]int64 {
	b.mu.Lock()
	defer b.mu.Unlock()
	c := map[string]int64{"ma_points": 0, "converted_bars": 0, "source_scans": 0, "source_rows": 0, "source_bytes": 0, "blocks": 0, "spool_bytes": 0}
	for _, counter := range b.observed {
		for k, v := range counter.Snapshot() {
			if strings.HasSuffix(k, "_peak_bytes") {
				c[k] = max(c[k], v)
			} else {
				c[k] += v
			}
		}
	}
	b.observed = nil
	return c
}

type storageBytes map[string]int64

func (s storageBytes) total() int64 {
	return s["jobs"] + s["previews"] + s["manifests"] + s["blocks"] + s["outputs"]
}

// The benchmark owns its database. Measure rows visible to the database,
// separately from table sizes, which include space retained for later reuse.
func (b *serviceBench) storage(t *testing.T, ctx context.Context) storageBytes {
	var jobs, previews, manifests, blocks, outputs, raw, physical int64
	check(t, b.db.QueryRowContext(ctx, `
		SELECT (SELECT coalesce(sum(pg_column_size(config)),0) FROM backtest_job),
		(SELECT coalesce(sum(pg_column_size(p)),0) FROM backtest_preflight p),
		(SELECT coalesce(sum(length(manifest)),0) FROM replay_manifest),
		(SELECT coalesce(sum(length(payload)),0) FROM replay_block),
		(SELECT coalesce(sum(pg_column_size(o)),0) FROM backtest_order o)+
		(SELECT coalesce(sum(pg_column_size(t)),0) FROM backtest_trade t)+
		(SELECT coalesce(sum(pg_column_size(s)),0) FROM backtest_portfolio_snapshot s)+
		(SELECT coalesce(sum(pg_column_size(e)),0) FROM backtest_explain_log e)+
		(SELECT coalesce(sum(pg_column_size(r)),0) FROM backtest_report r),
		(SELECT coalesce(sum(length(body)),0) FROM backtest_preflight)+
		(SELECT coalesce(sum(coalesce(pg_column_size(config->'verified_sessions'),0)+coalesce(pg_column_size(config->'replay_data'),0)),0) FROM backtest_job),
		(SELECT sum(pg_total_relation_size(oid)) FROM pg_class WHERE relkind='r' AND (relname LIKE 'replay_%' OR relname LIKE 'backtest_%'))
	`).Scan(&jobs, &previews, &manifests, &blocks, &outputs, &raw, &physical))
	return storageBytes{"jobs": jobs, "previews": previews, "manifests": manifests, "blocks": blocks, "outputs": outputs, "raw": raw + manifests + blocks, "physical": physical}
}

// Use PostgreSQL's numeric JSON encoding directly to avoid a round trip through
// float64. Replace technical order IDs with their position in the ordered list.
func serviceDigests(t *testing.T, ctx context.Context, db *sql.DB, ids []int64, row benchJSON) {
	in, out := sha256.New(), sha256.New()
	var source, pgLimits string
	check(t, db.QueryRowContext(ctx, `SELECT jsonb_agg(jsonb_build_array(stock_code,trade_date,period,open_price,high_price,low_price,close_price,volume,data_version)
		ORDER BY stock_code,trade_date)::text, concat_ws('/',version(),current_setting('work_mem'),current_setting('shared_buffers')) FROM market_bar`).Scan(&source, &pgLimits))
	fmt.Fprintln(in, source)
	for i, id := range ids {
		var input, output string
		check(t, db.QueryRowContext(ctx, `SELECT jsonb_build_array(strategy_id,version_id,formula,universe,start_date,end_date,initial_capital,
			data_version,config->'coverage_digest')::text FROM backtest_job WHERE id=$1`, id).Scan(&input))
		check(t, db.QueryRowContext(ctx, `WITH orders AS (SELECT *,row_number() OVER(ORDER BY id) AS pos FROM backtest_order WHERE job_id=$1)
			SELECT jsonb_build_array(
				(SELECT jsonb_agg(to_jsonb(e)-'job_id' ORDER BY trade_date) FROM backtest_explain_log e WHERE job_id=$1),
				(SELECT jsonb_agg(to_jsonb(o)-'job_id'-'id' ORDER BY pos) FROM orders o),
				(SELECT jsonb_agg((to_jsonb(t)-'job_id'-'id'-'order_id')||jsonb_build_object('parent',o.pos) ORDER BY t.id)
				 FROM backtest_trade t LEFT JOIN orders o ON o.id=t.order_id WHERE t.job_id=$1),
				(SELECT jsonb_agg(to_jsonb(p)-'job_id' ORDER BY trade_date) FROM backtest_portfolio_snapshot p WHERE job_id=$1),
				(SELECT to_jsonb(r)-'job_id'-'generated_at' FROM backtest_report r WHERE job_id=$1)
			)::text`, id).Scan(&output))
		fmt.Fprintln(in, i, input)
		fmt.Fprintln(out, i, output)
	}
	limits := fmt.Sprint(runtime.Version(), runtime.GOOS, runtime.GOARCH, runtime.NumCPU(), runtime.GOMAXPROCS(0), os.Getenv("GOGC"), os.Getenv("GOMEMLIMIT"), pgLimits)
	row["input_digest"], row["output_digest"] = fmt.Sprintf("%x", in.Sum(nil)), fmt.Sprintf("%x", out.Sum(nil))
	row["resources"], row["resource_digest"] = limits, fmt.Sprintf("%x", sha256.Sum256([]byte(limits)))
}
