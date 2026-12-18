//go:build integration

package tests

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	app "github.com/agoXQ/QuantLab/app/backtest/application/backtest"
	"github.com/agoXQ/QuantLab/app/backtest/domain/security"
	"github.com/agoXQ/QuantLab/app/backtest/domain/strategysync"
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
	"github.com/agoXQ/QuantLab/pkg/tradingplan"
	"github.com/google/uuid"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/test/bufconn"
	"net"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"sync"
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

func (r researchSource) Resolve(_ context.Context, _, _ int64) (*strategysync.StrategySnapshot, error) {
	return r.v, nil
}
func (r researchSource) LatestDataVersion(context.Context) (string, error) { return "price-test", nil }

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
func TestResearchRun(t *testing.T) {
	t.Setenv("MCP_SAVE_SECRET", strings.Repeat("m", 32))
	t.Setenv("MCP_BACKTEST_SECRET", strings.Repeat("s", 32))
	ctx := t.Context()
	db := researchDB(t)
	wire := researchTLS(t, db, 913, 5)
	journey := researchTLS(t, db, 914, 2)
	wire.login(t, 5, "")
	s, p := wire.store, wire.principal
	check(t, market.EnsureSchema(ctx, db))
	runSQL := func(q string, a ...any) { t.Helper(); _, e := db.Exec(q, a...); check(t, e) }
	runSQL(`INSERT INTO security(stock_code,listing_date) VALUES('000001','2023-01-01'),('000002','2025-01-01');
 INSERT INTO trading_calendar SELECT d,true,now() FROM generate_series('2024-01-01'::date,'2024-04-12'::date,'1 day') d;
 INSERT INTO market_bar(stock_code,trade_date,period,open_price,high_price,low_price,close_price,volume,data_version)
 SELECT '000001',trade_date,'day',10,11,9,10,CASE WHEN trade_date='2024-04-02' THEN 0 ELSE 100 END,'price-test' FROM trading_calendar`)
	cov := &mp.CoverageRequest{Codes: []string{"000001", "000002"}, Start: "2024-04-01", End: "2024-04-12", Warmup: 60, DataVersion: "price-test"}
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
	fx := newFixture(t)
	calendar := daily(time.Date(2024, 4, 1, 0, 0, 0, 0, time.UTC), 12)
	bars := linearBars(calendar, 25, 0.4)
	fx.provider.SetBars("000001", bars)
	fx.provider.SetCalendar(calendar)
	fx.formula.SetBars("000001", formulaBars(bars))
	source := researchSource{&strategysync.StrategySnapshot{StrategyID: 1, VersionID: 2, AuthorID: p.Owner, FormulaText: "CLOSE > 1", FormulaProfile: "tdx_daily_v1"}}
	repo := pg.NewJobRepository(db)
	engine := app.NewService(app.Dependencies{VerifyCoverage: svc.VerifyCoverage(db, "pre"), Jobs: repo, Orders: pg.NewOrderRepository(db), Trades: pg.NewTradeRepository(db), Portfolios: pg.NewPortfolioRepository(db), Reports: pg.NewReportRepository(db), Explains: pg.NewExplainRepository(db), Executor: fx.executor, Matching: matching.NewNextOpenEngine(matching.EngineConfig{}), MarketData: fx.provider, MarketVersions: source, Securities: security.StaticSource{Codes: []string{"000001"}}})
	l := bufconn.Listen(1 << 20)
	// Exercise one slow call per path, without changing subsequent retries.
	delayed := map[string]bool{bt.BacktestService_Preflight_FullMethodName: true, bt.BacktestService_CreateFromPreview_FullMethodName: true}
	var mu sync.Mutex
	g := grpc.NewServer(grpc.UnaryInterceptor(func(ctx context.Context, req any, info *grpc.UnaryServerInfo, next grpc.UnaryHandler) (any, error) {
		mu.Lock()
		slow := delayed[info.FullMethod]
		delete(delayed, info.FullMethod)
		mu.Unlock()
		if slow {
			delay := 2100 * time.Millisecond
			if os.Getenv("MCP_RESEARCH_PROBE") == "1" && info.FullMethod == bt.BacktestService_Preflight_FullMethodName {
				delay = 9 * time.Second
			}
			if info.FullMethod == bt.BacktestService_Preflight_FullMethodName {
				if deadline, ok := ctx.Deadline(); !ok || time.Until(deadline) < 45*time.Second {
					t.Errorf("insufficient preflight budget: %v", deadline)
				}
			}
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(delay):
			}
		}
		return next(ctx, req)
	}))
	registerJourney(t, g, journey)
	sc := &svc.ServiceContext{Queue: queue.New(2), DB: db, MarketDataDB: db, StrategyResolver: source, BacktestSvc: engine}
	bt.RegisterBacktestServiceServer(g, server.NewBacktestServiceServer(sc))
	go g.Serve(l)
	defer g.Stop()
	conn, e := grpc.NewClient("passthrough:///local", grpc.WithTransportCredentials(insecure.NewCredentials()), grpc.WithContextDialer(func(context.Context, string) (net.Conn, error) { return l.Dial() }))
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
	runSQL("UPDATE market_bar SET data_version='price-test' WHERE trade_date='2024-04-03'")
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
	if r := preview(); r["valid"] != false || r["can_submit"] != false {
		t.Fatal("unproved start", r)
	}
	runSQL("UPDATE security SET listing_date='2024-01-01' WHERE stock_code='000001'")
	if r := preview(); r["valid"] != true || r["coverage"].(obj)["warmup_start"] != "2024-01-01" {
		t.Fatal("verified FILTER", r)
	}
	runSQL("UPDATE security SET listing_date='2023-01-01' WHERE stock_code='000001'")
	source.v.FormulaText = "CLOSE > REF(HHV(HIGH,80),1)"
	if r := preview(); r["coverage"].(obj)["warmup_start"] != "2024-01-11" {
		t.Error("long expression truncated to default 60 bars")
	}
	source.v.FormulaText = "CLOSE > 1"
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
	if batchFirst["can_submit"] != true {
		t.Fatal("batch preview", batchFirst)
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
	if os.Getenv("MCP_RESEARCH_PROBE") == "1" {
		runSQL("INSERT INTO market_bar(stock_code,trade_date,period,open_price,high_price,low_price,close_price,volume,data_version) VALUES('000003','2024-04-01','day',10,11,9,10,100,'price-test')")
		delete(args, "options")
	} else {
		runSQL("UPDATE market_bar SET close_price=11 WHERE trade_date='2024-04-01'")
	}
	check(t, transport.DispatchCompute(ctx, s, client))
	if r := op(drift); r["reason"] != "SNAPSHOT_UNAVAILABLE" || r["reservation"] != "released" {
		t.Fatal(r)
	}
	if n, e := s.Balance(ctx, p); n != 5 || e != nil {
		t.Fatal(n, e)
	}
	expired := submit()
	runSQL("UPDATE backtest_preflight SET expires_at=now()-interval '1 hour' WHERE id=$1", expired["preview_id"])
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
	runSQL("UPDATE backtest_preflight SET expires_at=clock_timestamp() WHERE id=$1", in["preview_id"])
	lost := &dropped{BacktestServiceClient: client}
	check(t, transport.DispatchCompute(ctx, s, lost))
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
	if lost.calls != 1 || saved["reservation"] != "consumed" || saved["usage_delta"] != float64(1) || call("backtest_run", in)["job_id"] != saved["job_id"] {
		t.Fatal(saved)
	}
	if r := call("backtest_list", obj{"operation_id": in["operation_id"]}); r["count"] != float64(1) {
		t.Fatal(r)
	}
	status := func(r obj) obj { return call("backtest_status", obj{"job_id": r["job_id"]}) }
	if r := status(saved); r["report_state"] != "REPORT_PENDING" || r["status"] != "created" {
		t.Fatal(r)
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
	check(t, engine.RunQueued(ctx, id))
	check(t, engine.RunQueued(ctx, id))
	if r := status(saved); r["status"] != "completed" || r["report_ready"] != true {
		t.Fatal(r)
	}
	var actual float64
	check(t, db.QueryRow("SELECT initial_capital FROM backtest_job WHERE id=$1", id).Scan(&actual))
	if actual != 100000 {
		t.Fatal("stored capital", actual)
	}
	verifyEvidence(t, cs, db, client, id)
	late := obj{"operation_id": uuid.NewString(), "job_id": saved["job_id"]}
	call("backtest_cancel", late)
	check(t, transport.DispatchCompute(ctx, s, client))
	if r := op(late); r["job_status"] != "completed" || r["usage_delta"] != float64(0) {
		t.Fatal(r)
	}
	committed, e := pg.NewReportRepository(db).Get(ctx, id)
	check(t, e)
	for _, cancel := range []bool{false, true} {
		run := submit()
		check(t, transport.DispatchCompute(ctx, s, client))
		row := op(run)
		id, e = repo.NextDelivery(ctx)
		check(t, e)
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
		if r := status(row); r["status"] != want || r["usage_delta"] != float64(1) || r["report_ready"] == true {
			t.Fatal(r)
		}
	}
	if n, e := s.Balance(ctx, p); e != nil || n != 2 {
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
	wire.revoke(t, cs)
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
