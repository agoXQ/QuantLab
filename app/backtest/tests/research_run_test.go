//go:build integration

package tests

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	app "github.com/agoXQ/QuantLab/app/backtest/application/backtest"
	jobmodel "github.com/agoXQ/QuantLab/app/backtest/domain/backtestjob"
	dm "github.com/agoXQ/QuantLab/app/backtest/domain/matching"
	"github.com/agoXQ/QuantLab/app/backtest/domain/order"
	"github.com/agoXQ/QuantLab/app/backtest/domain/security"
	"github.com/agoXQ/QuantLab/app/backtest/domain/strategysync"
	"github.com/agoXQ/QuantLab/app/backtest/domain/trade"
	frozenstore "github.com/agoXQ/QuantLab/app/backtest/infrastructure/frozen"
	"github.com/agoXQ/QuantLab/app/backtest/infrastructure/matching"
	queue "github.com/agoXQ/QuantLab/app/backtest/infrastructure/queue/memory"
	pg "github.com/agoXQ/QuantLab/app/backtest/infrastructure/repository/postgres"
	"github.com/agoXQ/QuantLab/app/backtest/internal/server"
	"github.com/agoXQ/QuantLab/app/backtest/internal/svc"
	bt "github.com/agoXQ/QuantLab/app/backtest/pb"
	"github.com/agoXQ/QuantLab/app/gateway/interfaces/handler"
	market "github.com/agoXQ/QuantLab/app/market/infrastructure/postgres"
	mp "github.com/agoXQ/QuantLab/app/market/pb"
	"github.com/agoXQ/QuantLab/app/mcp/infrastructure/oauth"
	"github.com/agoXQ/QuantLab/app/mcp/interfaces/transport"
	"github.com/agoXQ/QuantLab/pkg/privatecommand"
	"github.com/agoXQ/QuantLab/pkg/tradingplan"
	"github.com/google/uuid"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"google.golang.org/grpc"
	"google.golang.org/grpc/connectivity"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/test/bufconn"
	"google.golang.org/protobuf/reflect/protoreflect"
	"net"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func check(t *testing.T, e error) {
	t.Helper()
	if e != nil {
		t.Fatal(e)
	}
}
func setupBudget(t *testing.T, db *sql.DB, owner int64, n int) (oauth.Store, oauth.Principal) {
	s := oauth.Store{DB: db, Resource: "https://ql.example/mcp", Secret: []byte(strings.Repeat("k", 32))}
	p := oauth.Principal{Owner: owner, Client: uuid.NewString(), Grant: uuid.NewString(), Scopes: []string{"strategy:read", "backtest:run", "backtest:read"}}
	check(t, s.Register(p.Client, "https://host.example/cb"))
	_, e := db.Exec("INSERT INTO mcp.compute_limits VALUES($1,$2,now()+interval '1 hour')", owner, n)
	check(t, e)
	_, e = db.Exec("INSERT INTO mcp.grants(id,owner_id,client_id,resource,scopes,expires_at) VALUES($1,$2,$3,$4,'{strategy:read,backtest:run,backtest:read}',now()+interval '1 hour')", p.Grant, p.Owner, p.Client, s.Resource)
	check(t, e)
	_, e = db.Exec("INSERT INTO mcp.authorization_limits VALUES($1,$2)", p.Grant, n)
	check(t, e)
	return s, p
}
func TestResearchBudget(t *testing.T) {
	ctx := t.Context()
	db := researchDB(t)
	s, p := setupBudget(t, db, 912, 1)
	accept := func() error {
		id := uuid.NewString()
		if e := s.Remember(ctx, p, id, "digest", time.Now().Add(time.Minute).UnixMilli()); e != nil {
			return e
		}
		_, e := s.Accept(ctx, p, uuid.NewString(), []byte(id), oauth.Compute{Preview: id, Digest: "digest"})
		return e
	}
	ch := make(chan error, 2)
	for range 2 {
		go func() { ch <- accept() }()
	}
	a, b := <-ch, <-ch
	if a != nil {
		a, b = b, a
	}
	if a != nil || b != oauth.Budget {
		t.Fatal(a, b)
	}
	o, e := s.ClaimCompute(ctx)
	check(t, e)
	var protected bool
	check(t, db.QueryRow("SELECT due>clock_timestamp()+interval '55 seconds' FROM mcp.operations WHERE command_id=$1", o.Command).Scan(&protected))
	if !protected {
		t.Fatal("claim expires before dispatch deadline")
	}
	check(t, s.Resolve(ctx, o, 0, 0, "UNKNOWN"))
	_, e = db.Exec("UPDATE mcp.usage_ledger SET period=period-1,created_at=now()-interval '6 minutes' WHERE owner_id=912")
	check(t, e)
	if n, e := s.Overdue(ctx); e != nil || n != 1 {
		t.Fatal(n, e)
	}
	if e = accept(); e != oauth.Budget {
		t.Fatal("grant reset overnight", e)
	}
	_, e = db.Exec("UPDATE mcp.operations SET due=now() WHERE command_id=$1", o.Command)
	check(t, e)
	o, e = s.ClaimCompute(ctx)
	check(t, e)
	check(t, s.Resolve(ctx, o, 0, 0, "REJECTED"))
	o.Job = 99
	check(t, s.Resolve(ctx, o, 0, 0, ""))
	if n, e := s.Balance(ctx, p); n != 1 || e != nil {
		t.Fatal(n, e)
	}
	_, e = db.Exec("UPDATE mcp.compute_limits SET expires_at=now() WHERE owner_id=912")
	check(t, e)
	if e = accept(); e != oauth.Budget {
		t.Fatal("expired budget", e)
	}
}

type researchSource struct {
	v *strategysync.StrategySnapshot
}

func (r researchSource) Resolve(_ context.Context, sid, vid int64) (*strategysync.StrategySnapshot, error) {
	if vid == 98 {
		v := *r.v
		v.VersionID = vid
		v.FormulaText = "CLOSE + ("
		return &v, nil
	}
	if sid == 1 && vid == 61 {
		other := *r.v
		other.VersionID = vid
		other.FormulaText = "CLOSE > REF(HHV(HIGH,60),1)"
		return &other, nil
	}
	return r.v, nil
}
func (r researchSource) LatestDataVersion(context.Context) (string, error) {
	return "tushare-daily-raw-v1", nil
}

type dropped struct {
	bt.BacktestServiceClient
	calls int
}

func (d *dropped) CreateFromPreview(ctx context.Context, q *bt.ResearchCommand, opts ...grpc.CallOption) (*bt.ResearchReceipt, error) {
	d.calls++
	r, e := d.BacktestServiceClient.CreateFromPreview(ctx, q, opts...)
	if e == nil && r.State == "committed" {
		return nil, errors.New("reply lost")
	}
	return r, e
}

type revisionMatcher struct {
	dm.Engine
	afterTrade func()
}

func (r *revisionMatcher) Match(o []*order.Order, b map[string]dm.BarSnapshot, c dm.CostConfig) ([]*trade.Trade, []*order.Order) {
	trades, orders := r.Engine.Match(o, b, c)
	if len(trades) > 0 && r.afterTrade != nil {
		r.afterTrade()
		r.afterTrade = nil
	}
	return trades, orders
}

type proofChange string

func (d proofChange) Error() string { return "INPUT_SNAPSHOT_CHANGED: /private/secret_token" }
func (d proofChange) Difference() (string, string, string, string, string, int64) {
	return string(d), "2024-04-01", "2024-04-12", "sha256:" + strings.Repeat("a", 64), "sha256:" + strings.Repeat("b", 64), 2
}

type ackLoss struct{ bt.BacktestServiceClient }

func (a ackLoss) SettleResearch(c context.Context, q *bt.ResearchSettlement, opts ...grpc.CallOption) (*bt.TerminalReceipt, error) {
	r, e := a.BacktestServiceClient.SettleResearch(c, q, opts...)
	if e == nil && q.Decision != "" {
		return nil, context.DeadlineExceeded
	}
	return r, e
}
func TestResearchRun(t *testing.T) {
	t.Setenv("MCP_SAVE_SECRET", strings.Repeat("m", 32))
	t.Setenv("MCP_BACKTEST_SECRET", strings.Repeat("s", 32))
	ctx := t.Context()
	db := researchDB(t)
	budget := 5
	if os.Getenv("QL_QUOTA_MATRIX") == "1" {
		budget = 20
	}
	wire := researchTLS(t, db, 913, budget)
	journey := researchTLS(t, db, 914, 2)
	wire.login(t, budget, "")
	s, p := wire.store, wire.principal
	check(t, market.EnsureSchema(ctx, db))
	runSQL := func(q string, a ...any) { t.Helper(); _, e := db.Exec(q, a...); check(t, e) }
	runSQL(`INSERT INTO security(stock_code,listing_date) VALUES('000001','2023-01-01'),('000002','2025-01-01');
 INSERT INTO trading_calendar SELECT d,true,now() FROM generate_series('2024-01-01'::date,'2024-04-12'::date,'1 day') d;
 INSERT INTO market_bar(stock_code,trade_date,period,open_price,high_price,low_price,close_price,volume,data_version)
 SELECT '000001',trade_date,'day',10,11,9,10,CASE WHEN trade_date='2024-04-02' THEN 0 ELSE 100 END,'tushare-daily-raw-v1' FROM trading_calendar`)
	cov := &mp.CoverageRequest{Codes: []string{"000001", "000002"}, Start: "2024-04-01", End: "2024-04-12", Warmup: 60, DataVersion: "tushare-daily-raw-v1"}
	c, e := market.CheckResearchCoverage(ctx, db, cov)
	check(t, e)
	if !c.Ready || c.Suspended != 1 || c.Unlisted != 72 || c.OptionalMissing != 72 {
		t.Fatal(c)
	}
	runSQL(`CREATE SCHEMA IF NOT EXISTS market_ingest;
 CREATE TABLE market_ingest.daily_revision(id bigint PRIMARY KEY, source text, dataset text, trade_date date, withdrawn boolean,visible_at timestamptz default now());
 CREATE TABLE market_ingest.daily_revision_row(revision_id bigint,payload jsonb);
 INSERT INTO market_ingest.daily_revision(id,source,dataset,trade_date,withdrawn) SELECT row_number() over(order by d),'daoshare','trade_cal',d,false FROM generate_series('2024-01-01'::date,'2024-04-13'::date,'1 day') d;
 INSERT INTO market_ingest.daily_revision_row SELECT id,jsonb_build_object('is_open',trade_date<'2024-04-13') FROM market_ingest.daily_revision;`)
	cov.End = "2024-04-13"
	verified, err := market.CheckResearchCoverage(ctx, db, cov)
	check(t, err)
	if !verified.Ready || verified.Fingerprint != c.Fingerprint {
		t.Error("confirmed closed day not recognized", verified)
	}
	runSQL("UPDATE market_ingest.daily_revision SET withdrawn=true WHERE trade_date='2024-04-13'")
	if bad, err := market.CheckResearchCoverage(ctx, db, cov); err != nil || bad.Reason != "CALENDAR_GAP" {
		t.Fatal("withdrawn day", bad, err)
	}
	runSQL("UPDATE market_ingest.daily_revision SET withdrawn=false")
	runSQL(`UPDATE market_ingest.daily_revision_row SET payload='{"is_open":true}'`)
	if bad, err := market.CheckResearchCoverage(ctx, db, cov); err != nil || bad.Reason != "CALENDAR_GAP" {
		t.Fatal("missing open day", bad, err)
	}
	cov.End = "2024-04-12"
	cov.Required = []string{"amount"}
	c, e = market.CheckResearchCoverage(ctx, db, cov)
	check(t, e)
	if c.Ready || c.Missing != 72 {
		t.Fatal(c)
	}
	cov.Required = nil
	cov.Warmup = 120
	c, e = market.CheckResearchCoverage(ctx, db, cov)
	check(t, e)
	if c.Reason != "CALENDAR_GAP" {
		t.Fatal(c)
	}
	// A cash_v1 preview requires a frozen opening-limit batch, even when
	// every order is strictly inside the limits.
	runSQL(`UPDATE security SET exchange='SZSE';
 ALTER TABLE market_ingest.daily_revision_row ADD COLUMN object_code text;
 ALTER TABLE market_ingest.daily_revision ADD COLUMN revision_scope text NOT NULL DEFAULT 'full';
 INSERT INTO market_ingest.daily_revision(id,source,dataset,trade_date,withdrawn)
 SELECT 1000+id,source,'stk_limit',trade_date,false FROM market_ingest.daily_revision WHERE dataset='trade_cal';
 INSERT INTO market_ingest.daily_revision_row(revision_id,object_code,payload)
 SELECT id,'000001.SZ',jsonb_build_object('ts_code','000001.SZ','trade_date',to_char(trade_date,'YYYYMMDD'),'up_limit',12,'down_limit',8)
 FROM market_ingest.daily_revision WHERE dataset='stk_limit'`)
	fx := newFixture(t)
	calendar := daily(time.Date(2024, 4, 1, 0, 0, 0, 0, time.UTC), 12)
	bars := linearBars(calendar, 25, 0.4)
	fx.provider.SetBars("000001", bars)
	fx.provider.SetCalendar(calendar)
	fx.formula.SetBars("000001", formulaBars(bars))
	source := researchSource{&strategysync.StrategySnapshot{StrategyID: 1, VersionID: 2, AuthorID: p.Owner, FormulaText: "CLOSE > 1", FormulaProfile: "tdx_daily_v1"}}
	repo := pg.NewJobRepository(db)
	verify := svc.VerifyCoverage(db, "none", db)
	fault := os.Getenv("QL_FREEZE_FAULT")
	calls := 0
	var disconnect int64
	matcher := &revisionMatcher{Engine: matching.NewNextOpenEngine(matching.EngineConfig{})}
	var beforeVerify func()
	var failAfterSave, failBefore int64
	inject := map[int64]string{}
	engine := app.NewService(app.Dependencies{VerifyCoverage: func(c context.Context, j *jobmodel.BacktestJob) error {
		if j.ID == failBefore {
			return errors.Join(proofChange("market_block"), proofChange("coverage_digest"))
		}
		if j.ID == failAfterSave && j.Config.Execution != nil && j.Config.Execution.Stage == "POST_RUN_VERIFICATION" {
			var visible bool
			check(t, db.QueryRow("select exists(select from backtest_report where job_id=$1)", j.ID).Scan(&visible))
			if visible {
				t.Fatal("uncommitted report visible")
			}
			return fmt.Errorf("read /private/secret_token: %w", context.DeadlineExceeded)
		}
		if cause := inject[j.ID]; cause != "" {
			return errors.New(cause)
		}
		calls++
		if j.ID == disconnect {
			c, cancel := context.WithDeadline(c, time.Now().Add(-time.Second))
			defer cancel()
			return verify(c, j)
		}
		if beforeVerify != nil && calls%2 == 0 {
			beforeVerify()
			beforeVerify = nil
		}
		if fault != "" && (calls == 1 && strings.HasPrefix(fault, "pre") || calls == 2 && strings.HasPrefix(fault, "post")) {
			switch strings.Split(fault, "-")[1] {
			case "changed":
				x := *j
				x.Config.CoverageDigest = "changed"
				return verify(c, &x)
			case "missing":
				x := *j
				x.Config.SnapshotID = "missing"
				return verify(c, &x)
			case "corrupt":
				runSQL("UPDATE replay_block SET payload='bad'")
				return verify(c, j)
			case "timeout":
				expired, cancel := context.WithDeadline(c, time.Now().Add(-time.Second))
				defer cancel()
				return verify(expired, j)
			}
		}
		return verify(c, j)
	}, OpenFrozen: (frozenstore.Store{DB: db}).Open, Jobs: repo, Orders: pg.NewOrderRepository(db), Trades: pg.NewTradeRepository(db), Portfolios: pg.NewPortfolioRepository(db), Reports: pg.NewReportRepository(db), Explains: pg.NewExplainRepository(db), Executor: fx.executor, Matching: matcher, MarketData: fx.provider, MarketVersions: source, Securities: security.StaticSource{Codes: []string{"000001"}}})
	l := bufconn.Listen(1 << 20)
	var active atomic.Pointer[bufconn.Listener]
	active.Store(l)
	// Exercise one slow call per path, without changing subsequent retries.
	delayed := map[string]bool{bt.BacktestService_Preflight_FullMethodName: true, bt.BacktestService_PreflightBatch_FullMethodName: true, bt.BacktestService_CreateFromPreview_FullMethodName: true}
	var mu sync.Mutex
	delayOnce := func(ctx context.Context, method string) error {
		mu.Lock()
		slow := delayed[method]
		delete(delayed, method)
		mu.Unlock()
		if !slow {
			return nil
		}
		delay := 2100 * time.Millisecond
		if method == bt.BacktestService_Preflight_FullMethodName || method == bt.BacktestService_PreflightBatch_FullMethodName {
			if os.Getenv("MCP_RESEARCH_PROBE") == "1" {
				delay = 9 * time.Second
			}
			if deadline, ok := ctx.Deadline(); !ok || time.Until(deadline) < 45*time.Second {
				t.Errorf("insufficient preflight budget: %v", deadline)
			}
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(delay):
			return nil
		}
	}
	g := grpc.NewServer(grpc.UnaryInterceptor(func(ctx context.Context, req any, info *grpc.UnaryServerInfo, next grpc.UnaryHandler) (any, error) {
		if err := delayOnce(ctx, info.FullMethod); err != nil {
			return nil, err
		}
		return next(ctx, req)
	}), grpc.StreamInterceptor(func(srv any, ss grpc.ServerStream, info *grpc.StreamServerInfo, next grpc.StreamHandler) error {
		if err := delayOnce(ss.Context(), info.FullMethod); err != nil {
			return err
		}
		return next(srv, ss)
	}))
	registerJourney(t, g, journey)
	sc := &svc.ServiceContext{Queue: queue.New(2), DB: db, MarketDataDB: db, StrategyResolver: source, BacktestSvc: engine}
	sc.Config.MarketData.Adjustment = "none"
	bt.RegisterBacktestServiceServer(g, server.NewBacktestServiceServer(sc))
	go g.Serve(l)
	defer g.Stop()
	conn, e := grpc.NewClient("passthrough:///local", grpc.WithTransportCredentials(insecure.NewCredentials()), grpc.WithContextDialer(func(context.Context, string) (net.Conn, error) { return active.Load().Dial() }))
	check(t, e)
	defer conn.Close()
	client := bt.NewBacktestServiceClient(conn)
	type obj = map[string]any
	connect := wire.serve(t, client, conn)
	cs := connect()
	call := func(name string, in obj) obj {
		t.Helper()
		r, e := cs.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: in})
		check(t, e)
		if r.IsError && strings.Contains(fmt.Sprint(r.StructuredContent), "RATE_LIMITED") {
			select {
			case <-ctx.Done():
				t.Fatal(ctx.Err())
			case <-time.After(61 * time.Second):
			}
			r, e = cs.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: in})
			check(t, e)
		}
		if r.IsError {
			t.Fatal(name, r.StructuredContent)
		}
		return r.StructuredContent.(obj)
	}
	if call("research_guide", obj{"topic": "execution", "profile": "tdx_daily_v1"})["digest"] == nil {
		t.Fatal("tool-only guide missing")
	}
	args := obj{"strategy_id": "1", "version_id": "2", "start": cov.Start, "end": cov.End}
	preview := func() obj { return call("backtest_preview", args) }
	explicit := obj{"strategy_id": "1", "version_id": "2", "start": cov.Start, "end": cov.End, "options": obj{"universe": []string{"000002", "000001"}}}
	response, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "backtest_preview", Arguments: explicit})
	check(t, err)
	if os.Getenv("MCP_RESEARCH_PROBE") == "1" {
		pending := response.StructuredContent.(obj)
		if pending["status"] != "PENDING" || pending["can_submit"] != false || pending["preview_id"] != nil || pending["usage_delta"] != float64(0) {
			t.Fatal("unsafe pending", pending)
		}
		explicit["options"].(obj)["preflight_id"] = pending["preflight_id"].(string)
		for i := 0; i < 8; i++ {
			time.Sleep(500 * time.Millisecond)
			response, err = cs.CallTool(ctx, &mcp.CallToolParams{Name: "backtest_preview", Arguments: explicit})
			check(t, err)
			if response.IsError {
				t.Fatal("poll", response.StructuredContent)
			}
			if response.StructuredContent.(obj)["status"] != "PENDING" {
				break
			}
		}
		if response.StructuredContent.(obj)["can_submit"] != true {
			t.Fatal("lost receipt", response.StructuredContent)
		}
		repeat, e := cs.CallTool(ctx, &mcp.CallToolParams{Name: "backtest_preview", Arguments: explicit})
		check(t, e)
		if !repeat.IsError || repeat.StructuredContent.(obj)["error"].(obj)["code"] != "PREFLIGHT_EXPIRED" {
			t.Fatal("poll replay", repeat.StructuredContent)
		}
	}
	if response.IsError || response.StructuredContent.(obj)["universe_count"] != float64(2) {
		t.Error("explicit universe missing", response.StructuredContent)
	}
	if os.Getenv("MCP_RESEARCH_PROBE") == "1" {
		runSQL("INSERT INTO security(stock_code,listing_date) VALUES ('000003','2023-01-01')")
		args["options"] = obj{"universe": []string{"000001", "000003"}}
		if strict := preview(); strict["reason"] != "PRICE_GAP" || strict["can_submit"] != false {
			t.Fatal("strict changed", strict)
		}
		args["options"] = obj{"universe": []string{"000003"}, "data_quality_mode": "research"}
		if empty := preview(); empty["reason"] != "NO_COMPLETE_SAMPLE" || empty["can_submit"] != false || empty["preview_id"] != nil {
			t.Fatal("empty pool accepted", empty)
		}
		args["options"] = obj{"universe": []string{"000001", "000003"}, "data_quality_mode": "research"}
		r := preview()
		if r["valid"] != true || r["can_submit"] != true || r["data_quality_mode"] != "research" || r["excluded_count"] != float64(1) || r["excluded_symbols"].([]any)[0] != "000003" || r["requested_universe_count"] != float64(2) || r["universe_count"] != float64(1) || r["universe"].([]any)[0] != "000001" || r["quality_warning"] == nil {
			t.Fatal("missing research consent", r)
		}
		delete(args, "options")
	}
	args["version_id"] = "99"
	if preview()["reason"] != "NOT_FOUND" {
		t.Fatal("mismatched version")
	}
	args["version_id"] = "2"
	source.v.FormulaProfile = "quantlab_v1"
	if preview()["reason"] != "PROFILE_RETIRED" {
		t.Fatal("legacy")
	}
	source.v.FormulaProfile = "tdx_daily_v1"
	source.v.TradingPlan = &tradingplan.Plan{Version: 2}
	args["options"] = obj{"execution_mode": "trading"}
	if preview()["reason"] != "PLAN_CONFLICT" {
		t.Fatal("override")
	}
	delete(args, "options")
	source.v.TradingPlan = &tradingplan.Plan{Version: 2, EntryMode: "direct", ExitMode: "external", PositionMode: "equal", MaxPositions: 3, BuySteps: []*tradingplan.Step{{Ratio: 1}}}
	if r := preview(); r["valid"] != true {
		t.Fatal("plan", r)
	}
	if preview()["capital"] != float64(1000000) {
		t.Fatal("legacy default")
	}
	runSQL("UPDATE market_bar SET data_version='other' WHERE trade_date='2024-04-03'")
	gap := preview()
	runSQL("UPDATE market_bar SET data_version='tushare-daily-raw-v1' WHERE trade_date='2024-04-03'")
	if gap["reason"] != "PRICE_GAP" || gap["can_submit"] != false || gap["preview_id"] != nil {
		t.Fatal("gap must block without a credential", gap)
	}
	var outcome string
	check(t, db.QueryRow("SELECT outcome FROM mcp.audit_events WHERE owner_id=$1 AND action='backtest_preview' ORDER BY seq DESC LIMIT 1", p.Owner).Scan(&outcome))
	if outcome != "PRICE_GAP" {
		t.Errorf("expected PRICE_GAP audit, got %q", outcome)
	}
	examples, _ := gap["coverage"].(obj)["examples"].([]any)
	if len(examples) != 1 || examples[0].(obj)["symbol"] != "000001" || examples[0].(obj)["date"] != "2024-04-03" || examples[0].(obj)["field"] != "bar" || examples[0].(obj)["reason"] != "MISSING_BAR" {
		t.Fatal("missing actionable gap example", gap["coverage"])
	}
	args["options"] = obj{"initial_capital": 100000.01, "commission_rate": 0.0002, "min_commission": 2.5, "slippage_rate": 0.0005, "stamp_duty_rate": 0.0006}
	feePreview := preview()
	feeConfig, _ := feePreview["config"].(obj)
	if feePreview["valid"] != true || feePreview["capital"] != 100000.01 || feeConfig["commission_rate"] != 0.0002 || feeConfig["min_commission"] != 2.5 || feeConfig["slippage_rate"] != 0.0005 || feeConfig["stamp_duty_rate"] != 0.0006 {
		t.Fatal("signed fee configuration", feePreview)
	}
	args["options"] = obj{"stamp_duty_mode": "historical"}
	if r := preview(); r["valid"] != true || r["config"].(obj)["stamp_duty_version"] != "cn-a-duty-20261216.1" {
		t.Fatal("historical duty not frozen", r)
	}
	args["options"] = obj{"initial_capital": 100000.01}
	if got := preview(); got["capital"] != 100000.01 || got["valid"] != true {
		t.Fatal("V2 cents", got)
	}
	delete(args, "options")
	source.v.TradingPlan = nil
	source.v.FormulaText = "FILTER(CLOSE > 1,3)"
	filtered := preview()
	if filtered["valid"] != true || filtered["can_submit"] != true || filtered["filter_mode"] != "run_start_v1" || filtered["filter_start"] != "2024-04-01" || filtered["coverage"].(obj)["warmup_start"] != "2024-04-01" {
		t.Fatal("run-scoped FILTER preview", filtered)
	}
	// An independent stateful input still requires a proven history.
	source.v.FormulaText += " AND EMA(CLOSE,5)>0"
	if r := preview(); r["valid"] != false || r["can_submit"] != false {
		t.Fatal("unproved start", r)
	}
	runSQL("UPDATE security SET listing_date='2024-01-01' WHERE stock_code='000001'")
	if r := preview(); r["valid"] != true || r["coverage"].(obj)["warmup_start"] != "2024-01-01" {
		t.Fatal("verified EMA alongside FILTER", r)
	}
	runSQL("UPDATE security SET listing_date='2023-01-01' WHERE stock_code='000001'")
	source.v.FormulaText = "CLOSE > REF(HHV(HIGH,80),1)"
	if r := preview(); r["coverage"].(obj)["warmup_start"] != "2024-01-11" {
		t.Error("long expression truncated to default 60 bars")
	}
	source.v.FormulaText = "CLOSE > 1"
	// Poll the same peer group, preserving the inputs bound to each ticket.
	batchReady := func(inputs ...obj) []any {
		queries := make([]obj, len(inputs))
		for i, in := range inputs {
			q := obj{}
			for k, v := range in {
				q[k] = v
			}
			opts := obj{}
			if old, ok := in["options"].(obj); ok {
				for k, v := range old {
					opts[k] = v
				}
			}
			q["options"] = opts
			queries[i] = q
		}
		results := make([]any, len(inputs))
		for round := 0; round < 50; round++ {
			items := call("backtest_batch_preview", obj{"previews": queries})["items"].([]any)
			pending := false
			for i, v := range items {
				if results[i] != nil {
					continue
				}
				item := v.(obj)
				if item["reason"] == "PREFLIGHT_PENDING" {
					pending = true
					queries[i]["options"].(obj)["preflight_id"] = item["preflight_id"]
				} else {
					results[i] = v
				}
			}
			if !pending {
				return results
			}
			time.Sleep(100 * time.Millisecond)
		}
		t.Fatal("batch preview did not finish")
		return nil
	}
	if os.Getenv("QL_WARMUP") == "1" {
		peer := obj{"strategy_id": "1", "version_id": "61", "start": cov.Start, "end": cov.End}
		group := func() []any {
			return batchReady(args, peer)
		}
		for i, v := range group() {
			x := v.(obj)
			if x["can_submit"] != true || x["effective_bars"] != float64(61) || x["required_bars"] != float64(60+i) || x["coverage"].(obj)["warmup_start"] != "2024-01-31" {
				t.Fatalf("window %d required=%v effective=%v cov=%v reason=%v", i, x["required_bars"], x["effective_bars"], x["coverage"].(obj)["warmup_start"], x["reason"])
			}
		}
		runSQL("delete from market_bar where trade_date='2024-01-31'")
		for _, v := range group() {
			if v.(obj)["can_submit"] != false {
				t.Fatal("insufficient warmup admitted")
			}
		}
		runSQL("insert into market_bar(stock_code,trade_date,period,open_price,high_price,low_price,close_price,volume,data_version) values('000001','2024-01-31','day',10,11,9,10,100,'tushare-daily-raw-v1')")
	}
	submit := func() obj {
		v := preview()
		if v["valid"] != true || v["can_submit"] != true || v["remaining"].(float64) < 1 {
			t.Fatal(v)
		}
		in := obj{"operation_id": uuid.NewString(), "preview_id": v["preview_id"], "digest": v["digest"]}
		if r := call("backtest_run", in); r["state"] != "accepted" {
			t.Fatal(r)
		}
		return in
	}
	op := func(in obj) obj { return call("operation_get", obj{"operation_id": in["operation_id"]}) }
	if os.Getenv("MCP_RESEARCH_PROBE") == "1" {
		args["options"] = obj{"universe": []string{"000001", "000003"}, "data_quality_mode": "research"}
	}
	bad := obj{"strategy_id": "0", "version_id": "2", "start": cov.Start, "end": cov.End}
	batch := call("backtest_batch_preview", obj{"previews": []any{args, bad}})
	if len(batch["items"].([]any)) != 2 || batch["items"].([]any)[1].(obj)["error"] == nil {
		t.Fatal("batch partial", batch)
	}
	batchFirst := batch["items"].([]any)[0].(obj)
	for i := 0; i < 50 && batchFirst["reason"] == "PREFLIGHT_PENDING"; i++ {
		time.Sleep(50 * time.Millisecond)
		poll := obj{}
		for k, v := range args {
			poll[k] = v
		}
		options := obj{}
		if old, ok := args["options"].(obj); ok {
			for k, v := range old {
				options[k] = v
			}
		}
		options["preflight_id"] = batchFirst["preflight_id"]
		poll["options"] = options
		batchFirst = call("backtest_batch_preview", obj{"previews": []any{poll}})["items"].([]any)[0].(obj)
	}
	if batchFirst["can_submit"] != true {
		t.Fatal("batch preview", batchFirst)
	}
	if os.Getenv("QL_QUOTA_MIXED") == "1" {
		runSQL("INSERT INTO security(stock_code,listing_date) VALUES ('000003','2023-01-01')")
		broken := obj{"strategy_id": "1", "version_id": "98", "start": cov.Start, "end": cov.End}
		gap := obj{"strategy_id": "1", "version_id": "2", "start": cov.Start, "end": cov.End, "options": obj{"universe": []string{"000003"}}}
		items := batchReady(broken, gap, args, args)
		for i, row := range items {
			if (row.(obj)["can_submit"] == true) != (i >= 2) {
				t.Fatal(i, row)
			}
		}
		if n, e := s.Balance(ctx, p); e != nil || n != 5 {
			t.Fatal(n, e)
		}
		runs := []any{}
		for _, row := range items[2:] {
			v := row.(obj)
			runs = append(runs, obj{"operation_id": uuid.NewString(), "preview_id": v["preview_id"], "digest": v["digest"]})
		}
		runSQL("UPDATE backtest_preflight SET expires_at=now()-interval '1 hour' WHERE id=$1", runs[0].(obj)["preview_id"])
		call("backtest_batch_run", obj{"runs": runs})
		for range 2 {
			check(t, transport.DispatchCompute(ctx, s, client))
		}
		expired, valid := op(runs[0].(obj)), op(runs[1].(obj))
		for _, row := range append(items[:2:2], expired) {
			action, _ := row.(obj)["next_action"].(string)
			if action == "" {
				t.Errorf("no corrective action for %v", row.(obj)["reason"])
			}
		}
		if expired["reservation"] != "released" || valid["job_id"] == nil {
			t.Fatal(expired, valid)
		}
		if n, e := s.Balance(ctx, p); e != nil || n != 4 {
			t.Fatal(n, e)
		}
		var jobs int
		check(t, db.QueryRow("SELECT count(*) FROM backtest_job WHERE user_id=$1", p.Owner).Scan(&jobs))
		if jobs != 1 {
			t.Fatal(jobs)
		}
		return
	}
	if os.Getenv("QL_QUOTA_RACE") == "1" {
		// The unchanged principal starts with five slots after all preflight rejections.
		if n, e := s.Balance(ctx, p); e != nil || n != 5 {
			t.Fatal("preflight charged", n, e)
		}
		for _, first := range []string{"CANCELLED", "RUNNING", "FAILED", "COMPLETED"} {
			input := submit()
			check(t, transport.DispatchCompute(ctx, s, client))
			id, e := repo.NextDelivery(ctx)
			check(t, e)
			j, e := repo.Get(ctx, id)
			check(t, e)
			check(t, j.MarkRunning(time.Now()))
			cancelRun := func() error {
				q := &bt.ResearchCommand{Action: "backtest_cancel", CommandId: uuid.NewString(), JobId: id}
				_, e := client.CancelByCommand(privatecommand.Sign(ctx, p.Owner, q), q)
				return e
			}
			if first == "FAILED" || first == "COMPLETED" {
				ok, e := repo.ClaimRun(ctx, j)
				check(t, e)
				if !ok {
					t.Fatal("lost claim")
				}
			}
			tx, e := db.Begin()
			check(t, e)
			defer tx.Rollback()
			_, e = tx.Exec("update backtest_job set status=$2::varchar,error_message=case when $2::varchar='FAILED' then 'DATABASE_UNAVAILABLE' end where id=$1", id, first)
			check(t, e)
			if first == "RUNNING" {
				_, e = tx.Exec("update backtest_dispatch set generation=1 where job_id=$1", id)
				check(t, e)
			}
			blocked := make(chan error, 1)
			go func() {
				if first == "CANCELLED" {
					ok, e := repo.ClaimRun(ctx, j)
					if ok {
						e = errors.New("revived cancelled job")
					}
					blocked <- e
					return
				}
				blocked <- cancelRun()
			}()
			waitFor(t, 4*time.Second, 10*time.Millisecond, func() bool {
				var b bool
				check(t, db.QueryRow("select exists(select from pg_stat_activity where datname=current_database() and wait_event_type='Lock' and query ilike '%backtest_job%')").Scan(&b))
				return b
			}, "terminal callback did not block")
			check(t, tx.Commit())
			check(t, <-blocked)
			check(t, transport.ReconcileTerminal(ctx, s, client))
			want := "consumed"
			if first == "CANCELLED" || first == "FAILED" {
				want = "released"
			}
			if op(input)["reservation"] != want {
				t.Fatal(first, op(input))
			}
		}
		if n, e := s.Balance(ctx, p); e != nil || n != 3 {
			t.Fatal(n, e)
		}
		return
	}
	if os.Getenv("QL_OUTAGE") == "1" {
		r := submit()
		// Roll the fixture back to the v1 settlement trigger BEFORE dispatch.
		runSQL("update mcp.usage_ledger set settlement_version=1 where owner_id=$1", p.Owner)
		check(t, transport.DispatchCompute(ctx, s, client))
		id, e := repo.NextDelivery(ctx)
		check(t, e)
		var supported bool
		check(t, db.QueryRow("select to_regprocedure('mcp.manage_inflight(uuid,bigint,bigint)') is not null").Scan(&supported))
		if !supported {
			t.Fatal("legacy in-flight debit cannot be enrolled")
		}
		var command string
		check(t, db.QueryRow("select command_id from backtest_command_receipt where job_id=$1 and action='backtest_run'", id).Scan(&command))
		for _, owner := range []int64{914, p.Owner, p.Owner} {
			var ok bool
			check(t, db.QueryRow("select mcp.manage_inflight($1,$2,$3)", command, owner, id).Scan(&ok))
			if ok != (owner == p.Owner) {
				t.Fatal("inflight binding", owner, ok)
			}
		}
		inject[id] = "EXECUTION_FAILED"
		if e = engine.RunQueued(ctx, id); e == nil {
			t.Fatal("expected unknown failure")
		}
		offline := s
		offline.DB, e = sql.Open("postgres", os.Getenv("MCP_TEST_DSN"))
		check(t, e)
		check(t, offline.DB.Close())
		if err := transport.ReconcileTerminal(ctx, offline, client); err == nil {
			t.Fatal("offline settlement appeared successful")
		}
		var adjustments int
		check(t, db.QueryRow("select count(*) from mcp.audit_events where owner_id=$1 and usage_delta=-1", p.Owner).Scan(&adjustments))
		if adjustments != 0 {
			t.Fatal("premature credit")
		}
		// The terminal event can now reconcile the original debit.
		check(t, transport.ReconcileTerminal(ctx, s, client))
		if op(r)["reservation"] != "pending" {
			t.Fatal("premature refund", op(r))
		}
		runSQL("update backtest_terminal set cause='DATABASE_UNAVAILABLE' where job_id=$1", id)
		again := func() { runSQL("update mcp.usage_ledger set next_check=now() where job_id=$1", id) }
		again()
		inspect := &bt.ResearchSettlement{CommandId: command, JobId: id}
		receipt, e := client.SettleResearch(privatecommand.Sign(ctx, p.Owner, inspect), inspect)
		check(t, e)
		for _, key := range []string{"event_id", "owner_id", "command_id", "job_id", "occurred_at"} {
			f := receipt.ProtoReflect().Descriptor().Fields().ByName(protoreflect.Name(key))
			if f == nil || !receipt.ProtoReflect().Has(f) {
				t.Errorf("missing receipt evidence %s", key)
			}
		}
		if e := transport.ReconcileTerminal(ctx, s, ackLoss{client}); !errors.Is(e, context.DeadlineExceeded) {
			t.Fatal("not interrupted", e)
		}
		var attempts int
		check(t, db.QueryRow("select coalesce((to_jsonb(l)->>'delivery_failures')::int,0) from mcp.usage_ledger l where job_id=$1", id).Scan(&attempts))
		if attempts != 1 {
			t.Errorf("lost ack not rescheduled %d", attempts)
		}
		again()
		check(t, transport.ReconcileTerminal(ctx, s, client))
		var delay int
		check(t, db.QueryRow("select coalesce((to_jsonb(l)->>'delivery_failures')::int,0) from mcp.usage_ledger l where job_id=$1", id).Scan(&delay))
		if delay != 0 {
			t.Fatal("retry not reset", delay)
		}
		var cmd string
		var rev, comp int
		check(t, db.QueryRow("select command_id,settlement_revision,(select count(*) from mcp.audit_events where owner_id=$2 and usage_delta=-1) from mcp.usage_ledger where job_id=$1 and acknowledged", id, p.Owner).Scan(&cmd, &rev, &comp))
		var net int
		check(t, db.QueryRow("select sum(usage_delta) from mcp.audit_events where owner_id=$1", p.Owner).Scan(&net))
		if net != 0 {
			t.Fatal("net after recovery", net)
		}
		if rev != 2 || comp != 1 || op(r)["reservation"] != "refunded" {
			t.Fatal(rev, comp, op(r))
		}
		for _, v := range []int64{1, 2} {
			q := &bt.ResearchSettlement{CommandId: cmd, JobId: id, Generation: 1, Decision: "pending", SettlementRevision: v}
			if _, e := client.SettleResearch(privatecommand.Sign(ctx, p.Owner, q), q); e == nil {
				t.Fatal("accepted stale or conflicting state", v)
			}
		}
		web, e := client.GetBacktest(metadata.NewOutgoingContext(ctx, metadata.Pairs("x-user-id", fmt.Sprint(p.Owner))), &bt.GetBacktestRequest{JobId: id})
		check(t, e)
		if web.Job.QuotaStatus != "refunded" {
			t.Fatal(web.Job.QuotaStatus)
		}
		return
	}
	if budget == 20 {
		checkpoint := func(held, used int) {
			t.Helper()
			var h, u, d, g, reports, audit int
			check(t, db.QueryRow(`select count(*) filter(where state='held'),count(*) filter(where state='consumed'),
 count(*) filter(where state!='released' and period=(now() at time zone 'Asia/Shanghai')::date),
 count(*) filter(where state!='released' and grant_id=$2),
 (select count(*) from backtest_report r join backtest_job j on r.job_id=j.id where j.user_id=$1),
 (select coalesce(sum(usage_delta),0) from mcp.audit_events where owner_id=$1)
 from mcp.usage_ledger where owner_id=$1`, p.Owner, p.Grant).Scan(&h, &u, &d, &g, &reports, &audit))
			n, e := s.Balance(ctx, p)
			check(t, e)
			if h != held || u != used || d != held+used || g != d || n != 20-d || reports != u || audit != u {
				t.Fatalf("checkpoint %d/%d: held=%d consumed=%d day=%d grant=%d left=%d reports=%d audit=%d", held, used, h, u, d, g, n, reports, audit)
			}
		}
		checkpoint(0, 0)
		batchRun := func(n int, mode string) []obj {
			var inputs []obj
			for range n {
				r := submit()
				check(t, transport.DispatchCompute(ctx, s, client))
				if op(r)["reservation"] != "held" || op(r)["job_id"] != call("backtest_run", r)["job_id"] {
					t.Fatal("duplicate", op(r))
				}
				inputs = append(inputs, r)
			}
			if mode == "first" {
				checkpoint(10, 0)
			} else if mode == "retry" {
				checkpoint(4, 6)
			}
			for i, r := range inputs {
				row := op(r)
				target := row["job_id"]
				want := "consumed"
				if mode == "cancel" {
					call("backtest_cancel", obj{"job_id": target, "operation_id": uuid.NewString()})
					check(t, transport.DispatchCompute(ctx, s, client))
					want = "released"
				} else {
					id, e := repo.NextDelivery(ctx)
					check(t, e)
					if fmt.Sprint(id) != target {
						t.Fatal("order", id, target)
					}
					if mode == "first" && i >= 6 {
						inject[id] = []string{"INPUT_SNAPSHOT_CHANGED", "MARKET_DATA_READ_FAILED", "DATABASE_UNAVAILABLE", "RESULT_PERSIST_FAILED"}[i-6]
						want = "released"
					}
					e = engine.RunQueued(ctx, id)
					if (e != nil) != (want == "released") {
						t.Fatal(e)
					}
				}
				runSQL("update mcp.usage_ledger set next_check=case when job_id=$1 then now() else now()+interval '1 minute' end where not acknowledged", target)
				check(t, transport.ReconcileTerminal(ctx, s, client))
				for range 2 {
					detail := call("backtest_status", obj{"job_id": target})
					if detail["quota_status"] != want || op(r)["reservation"] != want || detail["report_ready"] != (want == "consumed") {
						t.Fatal("inconsistent quota", detail, op(r))
					}
				}
			}
			return inputs
		}
		batchRun(10, "first")
		checkpoint(0, 6)
		batchRun(5, "cancel")
		checkpoint(0, 6)
		batchRun(4, "retry")
		checkpoint(0, 10)
		runSQL("update mcp.usage_ledger set acknowledged=false,next_check=now() where owner_id=$1", p.Owner)
		for range 19 {
			check(t, transport.ReconcileTerminal(ctx, s, client))
		}
		checkpoint(0, 10)
		return
	}
	drift := obj{"operation_id": uuid.NewString(), "preview_id": batchFirst["preview_id"], "digest": batchFirst["digest"]}
	expectEvidenceError(t, cs, "backtest_batch_run", obj{"runs": []any{drift, drift}}, "INVALID_INPUT")
	stale := obj{"operation_id": uuid.NewString(), "preview_id": uuid.NewString(), "digest": batchFirst["digest"]}
	accepted := call("backtest_batch_run", obj{"runs": []any{drift, stale}})
	if accepted["items"].([]any)[1].(obj)["error"] == nil {
		t.Fatal("stale preview", accepted)
	}
	if accepted["items"].([]any)[0].(obj)["state"] != "accepted" {
		t.Fatal(accepted)
	}
	if _, e = s.Accept(ctx, p, uuid.NewString(), []byte("duplicate"), oauth.Compute{Preview: drift["preview_id"].(string), Digest: drift["digest"].(string)}); e != oauth.Stale {
		t.Fatal("preview reused", e)
	}
	// Isolate the missing binding from a concurrent coverage change.
	runSQL("DELETE FROM replay_ref WHERE kind='preview' AND subject_id=$1", drift["preview_id"])
	check(t, transport.DispatchCompute(ctx, s, client))
	if r := op(drift); r["reason"] != "SNAPSHOT_UNAVAILABLE" || r["reservation"] != "released" {
		t.Fatal(r)
	}
	if n, e := s.Balance(ctx, p); n != 5 || e != nil {
		t.Fatal(n, e)
	}
	if os.Getenv("MCP_RESEARCH_PROBE") == "1" {
		runSQL("INSERT INTO market_bar(stock_code,trade_date,period,open_price,high_price,low_price,close_price,volume,data_version) VALUES('000003','2024-04-01','day',10,11,9,10,100,'tushare-daily-raw-v1')")
		delete(args, "options")
	} else {
		runSQL("UPDATE market_bar SET close_price=11 WHERE trade_date='2024-04-01'")
	}
	foreign := submit()
	runSQL("update backtest_preflight set grant_id=gen_random_uuid() where id=$1", foreign["preview_id"])
	check(t, transport.DispatchCompute(ctx, s, client))
	if r := op(foreign); r["reservation"] != "released" || r["state"] != "rejected" || r["job_id"] != nil {
		t.Fatal("wrong grant", r)
	}
	expired := submit()
	runSQL("UPDATE backtest_preflight SET expires_at=date_trunc('milliseconds',o.accepted_at)+interval '500 microseconds' FROM mcp.operations o WHERE o.operation_id=$1 AND id=$2", expired["operation_id"], expired["preview_id"])
	check(t, transport.DispatchCompute(ctx, s, client))
	if r := op(expired); r["state"] != "rejected" {
		t.Fatal(r)
	}
	original := preview()
	args["options"] = obj{"initial_capital": 100000}
	custom := preview()
	if custom["capital"] != float64(100000) || custom["sources"].(obj)["capital"] != "options" || custom["digest"] == original["digest"] {
		t.Fatal("unbound capital", custom)
	}
	if os.Getenv("MCP_HOLD_PROBE") == "1" {
		args["options"] = obj{"initial_capital": 100000, "stamp_duty_mode": "historical", "min_commission": 2.5, "commission_rate": 0.0002, "slippage_rate": 0.0005}
	}
	if os.Getenv("MCP_RESEARCH_PROBE") == "1" {
		args["options"] = obj{"initial_capital": 100000, "universe": []string{"000001", "000003"}, "data_quality_mode": "research"}
	}
	in := submit()
	runSQL("UPDATE backtest_preflight SET expires_at=date_trunc('milliseconds',o.accepted_at)+interval '1 millisecond' FROM mcp.operations o WHERE o.operation_id=$1 AND id=$2", in["operation_id"], in["preview_id"])
	lost := &dropped{BacktestServiceClient: client}
	check(t, transport.DispatchCompute(ctx, s, lost))
	// Change a live row after server acceptance, before reconciliation.
	// Changes prior to dispatch are rejected separately by TestWithdrawnPreview.
	runSQL("UPDATE market_bar SET close_price=10.5 WHERE trade_date='2024-04-03'")
	wire.stopped.Store(true)
	check(t, s.Migrate())
	cs.Close()
	cs = connect()
	listed, err := cs.ListTools(ctx, nil)
	check(t, err)
	for _, tool := range listed.Tools {
		if tool.Name == "backtest_run" || tool.Name == "backtest_preview" || tool.Name == "strategy_save" {
			t.Fatal("new runs active during drain")
		}
	}
	if r := op(in); r["state"] != "reconciling" || r["reservation"] != "held" {
		t.Fatal(r)
	}
	runSQL("UPDATE mcp.operations SET due=now() WHERE operation_id=$1", in["operation_id"])
	check(t, transport.DispatchCompute(ctx, s, lost))
	saved := op(in)
	wire.stopped.Store(false)
	if lost.calls != 1 || saved["reservation"] != "held" || saved["usage_delta"] != float64(0) || call("backtest_run", in)["job_id"] != saved["job_id"] {
		t.Fatal(saved)
	}
	if r := call("backtest_list", obj{"operation_id": in["operation_id"]}); r["count"] != float64(1) {
		t.Fatal(r)
	}
	status := func(r obj) obj { return call("backtest_status", obj{"job_id": r["job_id"]}) }
	if r := status(saved); r["report_state"] != "REPORT_PENDING" || r["status"] != "created" {
		t.Fatal(r)
	}
	for _, sec := range []int{299, 300, 301} {
		runSQL("UPDATE backtest_dispatch SET created_at=now()-$1::int*interval '1 second' WHERE job_id=$2", sec, saved["job_id"])
		q := status(saved)
		if (q["reason"] == "DISPATCH_DELAYED") != (sec > 300) || q["stage"] != "QUEUED" || q["stage_elapsed_ms"].(float64) < float64(sec*1000) || q["report_ready"] == true || q["retryable"] == true {
			t.Errorf("queue %d %v", sec, q)
		}
	}
	expectEvidenceError(t, cs, "backtest_report", obj{"job_id": saved["job_id"]}, "REPORT_PENDING")
	id, e := repo.NextDelivery(ctx)
	check(t, e)
	if fmt.Sprint(id) != saved["job_id"] {
		t.Fatal(id, saved)
	}
	runSQL("UPDATE backtest_dispatch SET due=now() WHERE job_id=$1", id)
	if again, e := pg.NewJobRepository(db).NextDelivery(ctx); e != nil || again != id {
		t.Fatal("lost queue", again, e)
	}
	runSQL("UPDATE market_bar SET close_price=9.5 WHERE trade_date='2024-04-03'")
	if fault != "" {
		err := engine.RunQueued(ctx, id)
		reason := map[string]string{"changed": "INPUT_SNAPSHOT_CHANGED", "missing": "INPUT_SNAPSHOT_UNAVAILABLE", "timeout": "MARKET_DATA_READ_FAILED", "corrupt": "INPUT_INTEGRITY_FAILED"}[strings.Split(fault, "-")[1]]
		j, e := repo.Get(ctx, id)
		check(t, e)
		var visible bool
		check(t, db.QueryRow("select exists(select from backtest_report where job_id=$1)", id).Scan(&visible))
		if err == nil || !strings.Contains(err.Error(), reason) || visible || j.Progress >= 1 || status(saved)["status"] != "failed" {
			t.Fatalf("%s err=%v visible=%t progress=%v status=%v", fault, err, visible, j.Progress, j.Status)
		}
		return
	}
	check(t, engine.RunQueued(ctx, id))
	check(t, engine.RunQueued(ctx, id))
	check(t, transport.ReconcileTerminal(ctx, s, client))
	if r := op(in); r["reservation"] != "consumed" || r["usage_delta"] != float64(1) {
		t.Fatal(r)
	}
	if r := status(saved); r["status"] != "completed" || r["report_ready"] != true {
		t.Fatal(r)
	}
	var actual float64
	check(t, db.QueryRow("SELECT initial_capital FROM backtest_job WHERE id=$1", id).Scan(&actual))
	if actual != 100000 {
		t.Fatal("stored capital", actual)
	}
	committedID := id
	if os.Getenv("QL_REPLAY_CASE") == "" {
		verifyEvidence(t, cs, db, client, id)
	}
	late := obj{"operation_id": uuid.NewString(), "job_id": saved["job_id"]}
	call("backtest_cancel", late)
	check(t, transport.DispatchCompute(ctx, s, client))
	if r := op(late); r["job_status"] != "completed" || r["usage_delta"] != float64(0) {
		t.Fatal(r)
	}
	committed, e := pg.NewReportRepository(db).Get(ctx, id)
	check(t, e)
	var failedID int64
	for _, cancel := range []bool{false, true} {
		run := submit()
		check(t, transport.DispatchCompute(ctx, s, client))
		row := op(run)
		id, e = repo.NextDelivery(ctx)
		check(t, e)
		if !cancel && os.Getenv("QL_REPLAY_CASE") == "retry" {
			failedID = id
			disconnect = id
			if e = engine.RunQueued(ctx, id); e == nil || !strings.Contains(e.Error(), "MARKET_DATA_READ_FAILED") {
				t.Fatal("unclassified read", e)
			}
			disconnect = 0
			check(t, transport.ReconcileTerminal(ctx, s, client))
			if r := status(row); r["quota_status"] != "released" || r["usage_delta"] != float64(0) {
				t.Fatal(r)
			}
			continue
		}
		j, e := repo.Get(ctx, id)
		check(t, e)
		check(t, j.MarkRunning(time.Now()))
		ok, e := repo.ClaimRun(ctx, j)
		check(t, e)
		if !ok {
			t.Fatal("claim")
		}
		if again, e := repo.ClaimRun(ctx, j); e != nil || again {
			t.Fatal("duplicate claim", e)
		}
		check(t, repo.Renew(ctx, id, j.Generation))
		out, closeOut, e := repo.BeginOutput(ctx, j)
		check(t, e)
		committed.JobID = id
		check(t, pg.NewReportRepository(db).Save(out, committed))
		var visible bool
		check(t, db.QueryRow("SELECT EXISTS(SELECT FROM backtest_report WHERE job_id=$1)", id).Scan(&visible))
		if visible {
			t.Fatal("uncommitted report leaked")
		}
		want := "failed"
		if cancel {
			want = "cancelled"
			args := obj{"operation_id": uuid.NewString(), "job_id": row["job_id"]}
			call("backtest_cancel", args)
			check(t, transport.DispatchCompute(ctx, s, client))
			if op(args)["usage_delta"] != float64(0) {
				t.Fatal(op(args))
			}
		} else {
			failedID = id
			runSQL("UPDATE backtest_dispatch SET lease_until=now() WHERE job_id=$1", id)
			_, e = repo.NextDelivery(ctx)
			check(t, e)
		}
		check(t, j.MarkCompleted(time.Now()))
		if e = repo.Update(out, j); e == nil {
			t.Fatal("late completion")
		}
		closeOut()
		check(t, db.QueryRow("SELECT EXISTS(SELECT FROM backtest_report WHERE job_id=$1)", id).Scan(&visible))
		if visible {
			t.Fatal("stale report survived")
		}
		check(t, transport.ReconcileTerminal(ctx, s, client))
		delta, quota := float64(0), "released"
		if cancel {
			delta, quota = 1, "consumed"
		}
		if r := status(row); r["status"] != want || r["usage_delta"] != delta || r["quota_status"] != quota || r["report_ready"] == true {
			t.Fatal(r)
		}
	}
	if n, e := s.Balance(ctx, p); e != nil || n != 3 {
		t.Fatal(n, e)
	}
	first := call("backtest_list", obj{"page": obj{"limit": 1}})
	second := call("backtest_list", obj{"page": obj{"limit": 1, "cursor": first["next_cursor"]}})
	if first["items"].([]any)[0].(obj)["job_id"] == second["items"].([]any)[0].(obj)["job_id"] {
		t.Fatal("cursor repeated a job")
	}
	if os.Getenv("MCP_LOCAL_SCALE") == "1" {
		localEvidenceBurst(t, db, cs, saved["job_id"].(string))
	}
	projected := func(id any, table string) string {
		var value string
		check(t, db.QueryRow("select coalesce(jsonb_agg(v order by v)::text,'[]') from (select to_jsonb(x)-'id'-'order_id'-'job_id'-'generated_at'-'created_at'-'updated_at' v from "+table+" x where job_id=$1) z", id).Scan(&value))
		if value == "[]" {
			t.Fatal("empty comparison", table)
		}
		return value
	}
	if os.Getenv("QL_REPLAY_CASE") == "retry" {
		control := submit()
		check(t, transport.DispatchCompute(ctx, s, client))
		baseline, e := repo.NextDelivery(ctx)
		check(t, e)
		if fmt.Sprint(baseline) != op(control)["job_id"] {
			t.Fatal("control")
		}
		check(t, engine.RunQueued(ctx, baseline))
		runSQL("UPDATE market_bar SET open_price=9")
		args["options"] = obj{"retry_of_job_id": fmt.Sprint(failedID)}
		v := preview()
		old, e := repo.Get(ctx, failedID)
		check(t, e)
		if v["can_submit"] != true || v["snapshot_id"] != old.Config.SnapshotID {
			t.Fatal("cannot retry", v["reason"])
		}
		in := obj{"operation_id": uuid.NewString(), "preview_id": v["preview_id"], "digest": v["digest"]}
		errs := make(chan error, 2)
		for range 2 {
			go func() {
				r, e := cs.CallTool(ctx, &mcp.CallToolParams{Name: "backtest_run", Arguments: in})
				if e == nil && r.IsError {
					e = fmt.Errorf("duplicate %v", r.StructuredContent)
				}
				errs <- e
			}()
		}
		for range 2 {
			check(t, <-errs)
		}
		check(t, transport.DispatchCompute(ctx, s, client))
		next, e := repo.NextDelivery(ctx)
		check(t, e)
		check(t, engine.RunQueued(ctx, next))
		child, e := repo.Get(ctx, next)
		check(t, e)
		orig, e := repo.Get(ctx, failedID)
		check(t, e)
		if child.Config.RetryOfJobID != failedID || child.Config.SnapshotID != old.Config.SnapshotID || child.Status != "COMPLETED" || orig.Status != "FAILED" || op(in)["job_id"] != fmt.Sprint(next) {
			t.Fatal("retry association", child.Config.RetryOfJobID, child.Status, orig.Status)
		}
		for _, table := range []string{"backtest_order", "backtest_trade", "backtest_portfolio_snapshot", "backtest_report"} {
			if projected(next, table) != projected(baseline, table) {
				t.Fatal("retry diverged", table)
			}
		}
		if n, e := s.Balance(ctx, p); e != nil || n != 1 {
			t.Fatal("double charge", n, e)
		}
		t.Setenv("QL_REPLAY_RETRY_TTL", "1h")
		runSQL("update backtest_job set finished_at=now()-interval '2 hours' where id=$1", failedID)
		tx, e := db.Begin()
		check(t, e)
		var manifest string
		check(t, tx.QueryRow("select snapshot_id from replay_ref where kind='job' and subject_id=$1 for share", fmt.Sprint(failedID)).Scan(&manifest))
		store := frozenstore.Store{DB: db}
		check(t, store.Collect(ctx))
		check(t, store.Verify(ctx, orig))
		check(t, tx.Commit())
		check(t, (frozenstore.Store{DB: db}).Collect(ctx))
		report := call("backtest_report", obj{"job_id": fmt.Sprint(next)})
		if report["snapshot_id"] != manifest || report["retry_of_job_id"] != fmt.Sprint(failedID) || report["config"].(obj)["coverage_digest"] != old.Config.CoverageDigest {
			t.Fatal("lost provenance after GC", report["snapshot_id"], report["retry_of_job_id"])
		}
		if v := preview(); v["can_submit"] == true || v["reason"] != "INPUT_SNAPSHOT_UNAVAILABLE" {
			t.Fatal("expired retry", v["reason"])
		}
		return
	}
	if os.Getenv("QL_REPLAY_CASE") == "revisions" {
		// Both previews must target the very same manifest as the baseline.
		runSQL("UPDATE market_bar SET close_price=10 WHERE trade_date='2024-04-03'")
		a, b := submit(), submit()
		for _, r := range []obj{a, b} {
			check(t, transport.DispatchCompute(ctx, s, client))
			if op(r)["state"] != "succeeded" {
				t.Fatal(op(r))
			}
		}
		original, e := repo.Get(ctx, committedID)
		check(t, e)
		runSQL("UPDATE market_bar SET open_price=11,close_price=11")
		v := preview()
		if v["snapshot_id"] == nil || v["snapshot_id"] == original.Config.SnapshotID {
			t.Fatalf("missing distinct public snapshot id: %v", v["snapshot_id"])
		}
		runSQL("ALTER TABLE market_bar RENAME TO offline_bars")
		for i, r := range []obj{a, b} {
			next, e := repo.NextDelivery(ctx)
			check(t, e)
			candidate, e := repo.Get(ctx, next)
			check(t, e)
			if fmt.Sprint(next) != op(r)["job_id"] || candidate.Config.SnapshotID != original.Config.SnapshotID {
				t.Fatal("manifest mismatch", next)
			}
			mutate := func() {
				runSQL("UPDATE offline_bars SET volume=volume+1,open_price=9; UPDATE market_ingest.daily_revision SET withdrawn=true")
			}
			if i == 0 {
				matcher.afterTrade = mutate
			} else {
				beforeVerify = mutate
			}
			check(t, engine.RunQueued(ctx, next))
			if matcher.afterTrade != nil || beforeVerify != nil {
				t.Fatal("missed barrier")
			}
			for _, table := range []string{"backtest_order", "backtest_trade", "backtest_portfolio_snapshot", "backtest_report"} {
				if projected(next, table) != projected(committedID, table) {
					t.Fatal("replay divergence", table)
				}
			}
		}
		return
	}
	attempt := submit()
	check(t, transport.DispatchCompute(ctx, s, client))
	pending := op(attempt)
	failAfterSave, e = repo.NextDelivery(ctx)
	check(t, e)
	if e = engine.RunQueued(ctx, failAfterSave); !errors.Is(e, context.DeadlineExceeded) {
		t.Fatal("expected post-run timeout", e)
	}
	detail := status(pending)
	if detail["error_code"] != "MARKET_DATA_READ_FAILED" || detail["stage"] != "POST_RUN_VERIFICATION" || detail["retryable"] != true || detail["requires_new_preview"] != false || detail["report_ready"] == true || detail["progress"].(float64) >= 1 || strings.Contains(fmt.Sprint(detail), "secret_token") {
		t.Fatal("unsafe post-run status", detail)
	}
	web, e := client.GetBacktest(metadata.NewOutgoingContext(ctx, metadata.Pairs("x-user-id", fmt.Sprint(p.Owner))), &bt.GetBacktestRequest{JobId: failAfterSave})
	check(t, e)
	if web.Job.DiagnosticId == "" || web.Job.DiagnosticId != detail["diagnostic_id"] || web.Job.ErrorCode != detail["error_code"] || web.Job.Stage != detail["stage"] {
		t.Fatal("cross-channel mismatch", web.Job, detail)
	}
	if _, e := client.GetBacktest(metadata.NewOutgoingContext(ctx, metadata.Pairs("x-user-id", "914")), &bt.GetBacktestRequest{JobId: failAfterSave}); e == nil {
		t.Fatal("cross-owner access")
	}
	for _, who := range []string{"", "914"} {
		c := ctx
		if who != "" {
			c = metadata.NewOutgoingContext(ctx, metadata.Pairs("x-user-id", who))
		}
		_, left := client.GetBacktest(c, &bt.GetBacktestRequest{JobId: failAfterSave})
		_, right := client.GetBacktest(c, &bt.GetBacktestRequest{JobId: failAfterSave + 100000})
		if left == nil || right == nil || left.Error() != right.Error() {
			t.Errorf("enumeration %s %v %v", who, left, right)
		}
	}
	if os.Getenv("QL_DIAG_QUOTA") == "1" {
		runSQL("alter table backtest_terminal rename to terminal_during_upgrade")
		legacy, err := client.GetBacktest(metadata.NewOutgoingContext(ctx, metadata.Pairs("x-user-id", fmt.Sprint(p.Owner))), &bt.GetBacktestRequest{JobId: failAfterSave})
		runSQL("alter table terminal_during_upgrade rename to backtest_terminal")
		if err != nil || !legacy.Job.McpCharged || legacy.Job.QuotaStatus != "unknown" {
			t.Fatal("rolling read", err, legacy)
		}
		ownerCtx := metadata.NewOutgoingContext(ctx, metadata.Pairs("x-user-id", fmt.Sprint(p.Owner)))
		for _, want := range []string{"pending", "released"} {
			if want == "released" {
				restarted := grpc.NewServer()
				bt.RegisterBacktestServiceServer(restarted, server.NewBacktestServiceServer(&svc.ServiceContext{DB: db, BacktestSvc: app.NewService(app.Dependencies{Jobs: pg.NewJobRepository(db)})}))
				listener := bufconn.Listen(1 << 20)
				go restarted.Serve(listener)
				defer restarted.Stop()
				active.Store(listener)
				g.Stop()
				conn.ResetConnectBackoff()
				conn.Connect()
				ready, stop := context.WithTimeout(ctx, 5*time.Second)
				defer stop()
				for state := conn.GetState(); state != connectivity.Ready; state = conn.GetState() {
					if !conn.WaitForStateChange(ready, state) {
						t.Fatal("reconnect timeout")
					}
				}
				cs = connect()
			}
			if want == "released" {
				runSQL("update mcp.usage_ledger set next_check=case when job_id=$1 then now() else now()+interval '1 minute' end where not acknowledged", failAfterSave)
				check(t, transport.ReconcileTerminal(ctx, s, client))
			}
			list, e := client.ListBacktests(ownerCtx, &bt.ListBacktestsRequest{Limit: 10})
			check(t, e)
			fresh, e := client.GetBacktest(ownerCtx, &bt.GetBacktestRequest{JobId: failAfterSave})
			check(t, e)
			for _, job := range []*bt.BacktestJob{fresh.Job, list.Jobs[0]} {
				if job.QuotaStatus != want || job.DiagnosticId != web.Job.DiagnosticId || job.ErrorCode != web.Job.ErrorCode || !job.McpCharged {
					t.Errorf("web %s quota=%s bound=%v", job.DiagnosticId, job.QuotaStatus, job.McpCharged)
				}
			}
			for _, item := range []obj{status(pending), call("backtest_list", obj{"page": obj{"limit": 1}})["items"].([]any)[0].(obj)} {
				if item["quota_status"] != want || item["diagnostic_id"] != detail["diagnostic_id"] || item["reason"] != "EXECUTION_FAILED" || item["error_code"] != detail["error_code"] || item["stage"] != detail["stage"] || item["retryable"] != true || item["requires_new_preview"] != false || item["usage_delta"] == float64(1) {
					t.Errorf("MCP %v %v", item["quota_status"], item["usage_delta"])
				}
			}
		}

		return
	}
	runSQL("UPDATE backtest_job SET progress=1,config=config-'execution',error_message='/secret_token' WHERE id=$1", failAfterSave)
	legacy := status(pending)
	if legacy["stage"] != "UNKNOWN" || legacy["reason"] != "EXECUTION_FAILED" || legacy["progress"].(float64) >= 1 || legacy["retryable"] != nil || legacy["quota_status"] != "pending" || strings.Contains(fmt.Sprint(legacy), "secret_token") {
		t.Error("legacy", legacy)
	}
	failAfterSave = 0
	change := submit()
	check(t, transport.DispatchCompute(ctx, s, client))
	failBefore, e = repo.NextDelivery(ctx)
	check(t, e)
	if engine.RunQueued(ctx, failBefore) == nil {
		t.Fatal("tamper accepted")
	}
	item := status(op(change))
	diffs, _ := item["differences"].([]any)
	if item["error_code"] != "INPUT_SNAPSHOT_CHANGED" || item["stage"] != "PRE_RUN_VERIFICATION" || item["requires_new_preview"] != true || item["retryable"] != false || len(diffs) != 2 || item["diagnostic_id"] == detail["diagnostic_id"] || strings.Contains(fmt.Sprint(item), "secret_token") {
		t.Fatalf("lost change evidence %v", item)
	}
	for _, d := range diffs {
		v := d.(obj)
		if v["count"] != float64(2) || v["start"] != "2024-04-01" || v["end"] != "2024-04-12" {
			t.Fatal(v)
		}
	}
	// Drain outstanding terminal events before testing a new grant.
	for {
		err := transport.ReconcileTerminal(ctx, s, client)
		if errors.Is(err, sql.ErrNoRows) {
			break
		}
		check(t, err)
	}
	wire.revoke(t, cs)
	if res, e := cs.CallTool(ctx, &mcp.CallToolParams{Name: "backtest_status", Arguments: obj{"job_id": pending["job_id"]}}); e == nil && (!res.IsError || strings.Contains(fmt.Sprint(res.StructuredContent), web.Job.DiagnosticId)) {
		t.Fatal("revoked diagnosis leaked")
	}
	if _, e = s.Lookup(ctx, p, in["operation_id"].(string), nil); e != sql.ErrNoRows {
		t.Fatal("revoked access", e)
	}
	webctx := metadata.NewOutgoingContext(ctx, metadata.Pairs("x-user-id", fmt.Sprint(p.Owner)))
	if root := os.Getenv("MCP_BROWSER_ROOT"); root != "" {
		web := httptest.NewServer(handler.ResearchFixture(client, p.Owner))
		defer web.Close()
		cmd := exec.CommandContext(ctx, "node", "scripts/mcp.save.mjs", web.URL, fmt.Sprintf("/backtests/%d?source=mcp", id))
		cmd.Dir = root
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatal(string(out), err)
		}
	}
	if r, e := client.GetBacktest(webctx, &bt.GetBacktestRequest{JobId: id}); e != nil || r.Job.Id != id {
		t.Fatal(r, e)
	}

	runSQL("INSERT INTO backtest_evidence_access VALUES (914,'{explanations}',now()+interval '1 hour')")
	webControl := journey.gateway(t, conn)
	journey.login(t, 2, webControl)
	cs = journey.serve(t, client, conn)()
	expectEvidenceError(t, cs, "backtest_report", obj{"job_id": saved["job_id"]}, "NOT_FOUND")
	tools, err := cs.ListTools(ctx, nil)
	check(t, err)
	available := map[string]bool{}
	for _, tool := range tools.Tools {
		available[tool.Name] = true
	}
	for _, name := range []string{"formula_check", "strategy_preview", "strategy_save", "strategy_get", "operation_get", "backtest_run", "backtest_compare"} {
		if !available[name] {
			t.Errorf("missing %s in same authorized session", name)
		}
	}
	runJourney(t, journey, conn, sc, call)
	verifyForms(t, journey, conn)

	journey.revokeWebsite(t, webControl, cs)
}

func TestResearchDailyBalance(t *testing.T) {
	ctx := t.Context()
	db := researchDB(t)
	s, p := setupBudget(t, db, 9521, 30)
	_, err := db.Exec("DELETE FROM mcp.compute_limits WHERE owner_id=$1", p.Owner)
	check(t, err)
	want := func(n int) {
		t.Helper()
		if got, e := s.Balance(ctx, p); e != nil || got != n {
			t.Fatalf("remaining = %d, %v; want %d", got, e, n)
		}
	}
	want(20)
	_, err = db.Exec("INSERT INTO mcp.compute_limits VALUES($1,0,now()+interval '1 day')", p.Owner)
	check(t, err)
	want(0)
	_, err = db.Exec("UPDATE mcp.compute_limits SET daily_limit=42 WHERE owner_id=$1", p.Owner)
	check(t, err)
	want(30)
}

func TestResearchDailyShared(t *testing.T) {
	ctx := t.Context()
	db := researchDB(t)
	s, p := setupBudget(t, db, 9522, 50)
	_, err := db.Exec("DELETE FROM mcp.compute_limits WHERE owner_id=$1", p.Owner)
	check(t, err)
	q := p
	q.Client, q.Grant = uuid.NewString(), uuid.NewString()
	check(t, s.Register(q.Client, "https://host.example/cb"))
	_, err = db.Exec("INSERT INTO mcp.grants(id,owner_id,client_id,resource,scopes,expires_at) VALUES($1,$2,$3,$4,'{strategy:read,backtest:run}',now()+interval '1 hour')", q.Grant, q.Owner, q.Client, s.Resource)
	check(t, err)
	_, err = db.Exec("INSERT INTO mcp.authorization_limits VALUES($1,50)", q.Grant)
	check(t, err)
	submit := func(who oauth.Principal) func() error {
		id, op := uuid.NewString(), uuid.NewString()
		check(t, s.Remember(ctx, who, id, "digest", time.Now().Add(time.Minute).UnixMilli()))
		return func() error {
			_, e := s.Accept(ctx, who, op, []byte(id), oauth.Compute{Preview: id, Digest: "digest"})
			return e
		}
	}
	first := submit(p)
	check(t, first())
	check(t, first())
	for range 18 {
		check(t, submit(p)())
	}
	ch := make(chan error, 2)
	start := make(chan struct{})
	for _, who := range []oauth.Principal{p, q} {
		run := submit(who)
		go func() { <-start; ch <- run() }()
	}
	close(start)
	a, b := <-ch, <-ch
	if a != nil {
		a, b = b, a
	}
	if a != nil || b != oauth.Budget {
		t.Fatalf("last slot: %v, %v", a, b)
	}
	if v, e := s.MyQuota(ctx, q.Owner); e != nil || v.Used != 20 || v.Remaining != 0 || v.Limit != 20 {
		t.Fatal(v, e)
	}
	if n, e := s.Balance(ctx, q); e != nil || n != 0 {
		t.Fatal(n, e)
	}
	_, err = db.Exec("UPDATE mcp.usage_ledger SET period=period-1 WHERE owner_id=$1", p.Owner)
	check(t, err)
	if n, e := s.Balance(ctx, p); e != nil || n != 20 {
		t.Fatal(n, e)
	}
	_, err = db.Exec("UPDATE mcp.operations SET state='rejected',payload=NULL WHERE owner_id=$1", p.Owner)
	check(t, err)
}

func TestReleaseUnusedPreview(t *testing.T) {
	t.Setenv("MCP_BACKTEST_SECRET", strings.Repeat("z", 32))
	db := researchDB(t)
	s, p := setupBudget(t, db, 917, 10)
	ctx := t.Context()
	sc := &svc.ServiceContext{DB: db}
	lis := bufconn.Listen(1 << 20)
	srv := grpc.NewServer()
	bt.RegisterBacktestServiceServer(srv, server.NewBacktestServiceServer(sc))
	go srv.Serve(lis)
	defer srv.Stop()
	conn, e := grpc.NewClient("passthrough:///internal", grpc.WithContextDialer(func(context.Context, string) (net.Conn, error) { return lis.Dial() }), grpc.WithTransportCredentials(insecure.NewCredentials()))
	check(t, e)
	defer conn.Close()
	client := bt.NewBacktestServiceClient(conn)
	exec := func(q string, args ...any) { t.Helper(); _, e := db.Exec(q, args...); check(t, e) }
	exec("insert into replay_manifest(snapshot_id,owner_id,manifest) values('p',917,'x')")
	ids := []string{uuid.NewString(), uuid.NewString()}
	for i, id := range ids {
		exec("insert into backtest_preflight(id,owner_id,client_id,grant_id,digest,expires_at) values($1,917,$2,$3,'p',now()-interval '1 minute')", id, p.Client, p.Grant)
		exec("insert into replay_ref values('preview',$1,'p')", id)
		check(t, s.Remember(ctx, p, id, "p", time.Now().Add(time.Minute).UnixMilli()))
		if i == 1 {
			_, e := s.Accept(ctx, p, uuid.NewString(), []byte("x"), oauth.Compute{Preview: id, Digest: "p"})
			check(t, e)
		}
		exec("update mcp.run_preview set expires_at=now()-interval '1 minute' where id=$1", id)
	}
	for range 2 {
		check(t, transport.ReleaseUnused(ctx, s, client))
	}
	var held string
	check(t, db.QueryRow("select string_agg(subject_id,',') from replay_ref where snapshot_id='p'").Scan(&held))
	if held != ids[1] {
		t.Fatalf("unclaimed ref not released or pending command lost: %s", held)
	}
}
