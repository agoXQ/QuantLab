//go:build integration

package tests

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"testing"

	pg "github.com/agoXQ/QuantLab/app/backtest/infrastructure/repository/postgres"
	syncsvc "github.com/agoXQ/QuantLab/app/backtest/infrastructure/strategysync"
	"github.com/agoXQ/QuantLab/app/backtest/internal/svc"
	bt "github.com/agoXQ/QuantLab/app/backtest/pb"
	fp "github.com/agoXQ/QuantLab/app/formula/pb"
	formula "github.com/agoXQ/QuantLab/app/formula/testsupport"
	"github.com/agoXQ/QuantLab/app/gateway/interfaces/handler"
	"github.com/agoXQ/QuantLab/app/mcp/interfaces/control"
	"github.com/agoXQ/QuantLab/app/mcp/interfaces/transport"
	cp "github.com/agoXQ/QuantLab/app/mcp/pb"
	strategies "github.com/agoXQ/QuantLab/app/strategy/infrastructure/repository/postgres"
	sp "github.com/agoXQ/QuantLab/app/strategy/pb"
	"github.com/agoXQ/QuantLab/app/strategy/testsupport"
	"github.com/google/uuid"
	"google.golang.org/grpc"
)

type journeyConn struct{ c *grpc.ClientConn }

func (c journeyConn) Conn() *grpc.ClientConn { return c.c }

func registerJourney(t *testing.T, g *grpc.Server, h *researchHTTPS) {
	check(t, strategies.EnsureSchema(t.Context(), h.store.DB))
	sp.RegisterStrategyServiceServer(g, testsupport.Strategies(h.store.DB))
	fp.RegisterFormulaServiceServer(g, formula.Formula())
	cp.RegisterMCPControlServer(g, &control.Service{Store: h.store})
}

func runJourney(t *testing.T, h *researchHTTPS, conn *grpc.ClientConn, sc *svc.ServiceContext, call func(string, evidenceMap) evidenceMap) {
	type obj = evidenceMap
	ctx := t.Context()
	s := h.store
	sc.StrategyResolver = syncsvc.NewGRPCResolver(journeyConn{conn})
	var refused bool
	check(t, s.DB.QueryRowContext(ctx, "SELECT count(*)=2 FROM mcp.oauth_transactions WHERE client_id=$1 AND decided_at IS NOT NULL", h.principal.Client).Scan(&refused))
	if !refused {
		t.Error("missing decline before new consent")
	}
	web := httptest.NewServer(handler.ConfirmationFixture(cp.NewMCPControlClient(conn), h.principal.Owner))
	defer web.Close()
	guide := call("research_guide", obj{"topic": "strategy", "profile": "tdx_daily_v1"})
	_, raw, found := strings.Cut(guide["text"].(string), "\n")
	var example obj
	if !found || json.Unmarshal([]byte(raw), &example) != nil {
		t.Fatal("strategy guide lacks runnable JSON")
	}
	if v := call("strategy_preview", example); v["valid"] != true || v["persisted"] != false {
		t.Fatal(v)
	}
	worker := sp.NewStrategyServiceClient(conn)
	client := bt.NewBacktestServiceClient(conn)
	if call("capabilities", obj{})["remaining"] != float64(2) {
		t.Fatal("expected two remaining runs")
	}
	save := func(text string, target obj) obj {
		t.Helper()
		validated := call("formula_check", obj{"profile": "tdx_daily_v1", "purpose": "selection", "text": text})
		if validated["validate"] != "passed" || validated["compile"] != "passed" {
			t.Fatal(validated)
		}
		args := obj{"draft": obj{"title": "Journey " + target["mode"].(string), "formula_profile": "tdx_daily_v1", "formula_text": text, "trading_plan": obj{"version": 2, "entry_mode": "direct", "exit_mode": "external", "max_positions": 3, "position_mode": "equal", "buy_steps": []obj{{"ratio": 1}}}}, "target": target}
		if os.Getenv("MCP_HOLD_PROBE") == "1" {
			draft := args["draft"].(obj)
			draft["sell_rule"] = "HOLD_DAYS>=4"
			draft["trading_plan"].(obj)["exit_mode"] = "clear"
		}
		preview := call("strategy_preview", args)
		if os.Getenv("MCP_HOLD_PROBE") == "1" && preview["backtest_ready"] != true {
			t.Fatal("holding rule not ready", preview)
		}
		if preview["valid"] != true || preview["changes_source_pointer"] != false {
			t.Fatal(preview)
		}
		op := uuid.NewString()
		args["operation_id"] = op
		args["digest"] = preview["digest"]
		pending := call("strategy_save", args)
		if pending["state"] != "awaiting_confirmation" {
			t.Fatal(pending)
		}
		key := pending["request_id"].(string)
		path := "/mcp/confirm/" + key
		if pending["confirm_url"] != h.server.URL+path {
			t.Fatal("confirmation link does not match the operation")
		}
		if root := os.Getenv("MCP_BROWSER_ROOT"); root != "" {
			cmd := exec.CommandContext(ctx, "node", "scripts/mcp.save.mjs", web.URL, path, text, fmt.Sprint(h.principal.Owner))
			cmd.Dir = root
			if out, e := cmd.CombinedOutput(); e != nil {
				t.Fatal(string(out), e)
			}
		} else {
			req, e := http.NewRequestWithContext(ctx, "POST", web.URL+"/api/v1/mcp/intents/"+key+"/decision", strings.NewReader(fmt.Sprintf(`{"approve":true,"digest":"%s"}`, preview["digest"])))
			check(t, e)
			req.Header.Set("Origin", "https://ql.example")
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("X-QuantLab-Control", "1")
			res, e := web.Client().Do(req)
			check(t, e)
			res.Body.Close()
			if res.StatusCode != 200 {
				t.Fatal("gateway decision failed", res.StatusCode)
			}
		}
		h.stopped.Store(true)
		paused := call("capabilities", obj{})
		for _, name := range paused["available"].([]any) {
			if name == "backtest_compare" {
				t.Error("compare exposed during independent rollback")
			}
			if name == "strategy_save" || name == "backtest_run" || name == "backtest_preview" {
				t.Fatal("write tool enabled while draining", name)
			}
		}
		check(t, transport.DispatchOne(ctx, s, worker))
		saved := call("operation_get", obj{"operation_id": op})
		h.stopped.Store(false)
		if saved["state"] != "succeeded" || saved["version_id"] == nil {
			t.Fatal(saved)
		}
		if replay := call("strategy_save", args); replay["version_id"] != saved["version_id"] {
			t.Fatal("save replay changed version")
		}
		return saved
	}
	run := func(saved obj) (string, string) {
		t.Helper()
		preview := call("backtest_preview", obj{"strategy_id": saved["strategy_id"], "version_id": saved["version_id"], "start": "2024-04-01", "end": "2024-04-12", "options": obj{"universe": []string{"000001"}}})
		if preview["can_submit"] != true || fmt.Sprint(preview["universe"]) != "[000001]" {
			t.Fatal(preview)
		}
		op := uuid.NewString()
		queued := call("backtest_run", obj{"operation_id": op, "preview_id": preview["preview_id"], "digest": preview["digest"]})
		if queued["state"] != "accepted" {
			t.Fatal(queued)
		}
		check(t, transport.DispatchCompute(ctx, s, client))
		receipt := call("operation_get", obj{"operation_id": op})
		if receipt["state"] != "succeeded" || receipt["usage_delta"] != float64(0) || receipt["quota_status"] != "held" {
			t.Fatal(receipt)
		}
		id, e := pg.NewJobRepository(s.DB).NextDelivery(ctx)
		check(t, e)
		key := fmt.Sprint(id)
		if key != receipt["job_id"] {
			t.Fatal(receipt)
		}
		check(t, sc.BacktestSvc.RunQueued(ctx, id))
		check(t, transport.ReconcileTerminal(ctx, s, client))
		if r := call("operation_get", obj{"operation_id": op}); r["usage_delta"] != float64(1) || r["quota_status"] != "consumed" {
			t.Fatal(r)
		}
		rows, next, e := s.History(ctx, h.principal.Owner, op, "", 20)
		check(t, e)
		states := map[string]int{}
		var delta int32
		for _, row := range rows {
			if row.Action != "backtest_run" || row.Client != h.principal.Client {
				t.Fatal("unexpected audit event")
			}
			states[row.Outcome]++
			delta += row.Delta
		}
		if next != "" || states["accepted"] != 1 || states["succeeded"] != 1 || states["consumed"] != 1 || delta != 1 {
			t.Fatalf("incorrect run audit: %v, delta %d", states, delta)
		}
		if call("backtest_status", obj{"job_id": key})["report_ready"] != true {
			t.Fatal("report missing")
		}
		report := call("backtest_report", obj{"job_id": key})
		if report["version_id"] != saved["version_id"] || report["strategy_id"] != saved["strategy_id"] {
			t.Fatal("wrong report version")
		}
		if call("backtest_details", obj{"job_id": key, "kind": "explanations"})["availability"] != "available" {
			t.Fatal("missing explanations")
		}
		return key, op
	}
	if call("research_guide", obj{"profile": "tdx_daily_v1", "topic": "strategy"})["digest"] == nil {
		t.Fatal("missing strategy guide")
	}
	original := save("CLOSE > 5", obj{"mode": "new"})
	baseline, _ := run(original)
	candidateVersion := save("CLOSE > 6", obj{"mode": "copy", "source_strategy_id": original["strategy_id"], "source_version_id": original["version_id"], "expected_current_id": original["version_id"]})
	if candidateVersion["strategy_id"] == original["strategy_id"] {
		t.Fatal("source overwritten")
	}
	if call("capabilities", obj{})["remaining"] != float64(1) {
		t.Fatal("copy spent compute quota")
	}
	candidate, candidateOp := run(candidateVersion)
	h.browser(t, web.URL, "/settings/mcp", "audit", candidateOp, 0)
	diff := call("backtest_compare", obj{"baseline_job_id": baseline, "candidate_job_id": candidate, "expected_changes": []string{"formula_text"}, "objective": obj{"metric": "max_drawdown", "direction": "lower"}})
	if diff["comparability"] != "comparable" || diff["verdict"] != "unmet" {
		t.Fatal(diff)
	}
	source := call("strategy_get", obj{"strategy_id": original["strategy_id"]})
	if os.Getenv("MCP_HOLD_PROBE") == "1" && source["rules"].(obj)["sell_rule"] != "HOLD_DAYS>=4" {
		t.Fatal("holding rule lost")
	}
	if source["version_id"] != original["version_id"] || source["rules"].(obj)["formula_text"] != "CLOSE > 5" {
		t.Fatal("source changed")
	}
	exhausted := call("backtest_preview", obj{"strategy_id": candidateVersion["strategy_id"], "version_id": candidateVersion["version_id"], "start": "2024-04-01", "end": "2024-04-12"})
	if exhausted["can_submit"] != false || exhausted["budget_reason"] != "QUOTA_EXCEEDED" {
		t.Fatal("empty budget allowed another run", exhausted)
	}
	if call("capabilities", obj{})["remaining"] != float64(0) {
		t.Fatal("incorrect charge")
	}

	var clean bool
	check(t, s.DB.QueryRowContext(ctx, `SELECT
 (SELECT count(*)=2 FROM strategy WHERE author_id=$1 AND visibility='PRIVATE') AND
 (SELECT count(*)=2 FROM backtest_job WHERE user_id=$1 AND status='COMPLETED') AND
 (SELECT count(*)=2 AND bool_and(state='consumed') FROM mcp.usage_ledger WHERE grant_id=$2) AND
 (SELECT count(*)=4 AND bool_and(state='succeeded') FROM mcp.operations WHERE grant_id=$2)`, h.principal.Owner, h.principal.Grant).Scan(&clean))
	if !clean {
		t.Fatal("unexpected strategy, job, ledger or operation state")
	}
	t.Log("two private versions and two completed jobs, zero pending operations, original preserved")
}
