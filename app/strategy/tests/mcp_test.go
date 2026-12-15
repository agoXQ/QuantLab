package tests

import (
	"context"
	"fmt"
	"github.com/agoXQ/QuantLab/app/mcp/interfaces/transport"
	st "github.com/agoXQ/QuantLab/app/strategy/application/strategy"
	"github.com/agoXQ/QuantLab/app/strategy/internal/server"
	"github.com/agoXQ/QuantLab/app/strategy/internal/svc"
	"github.com/agoXQ/QuantLab/app/strategy/pb"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/test/bufconn"
	"net"
	"strconv"
	"testing"
)

func TestMCPStrategyRead(t *testing.T) {
	ctx := t.Context()
	fx := newFixture(t)
	makeStrategy := func(owner int64) (string, string) {
		item, e := fx.svc.Create(ctx, st.CreateRequest{Title: "test plan", AuthorID: owner})
		if e != nil {
			t.Fatal(e)
		}
		v, e := fx.svc.CreateVersion(ctx, st.CreateVersionRequest{StrategyID: item.Strategy.ID, CallerID: owner, FormulaText: "CLOSE > 1"})
		if e != nil {
			t.Fatal(e)
		}
		return fmt.Sprint(item.Strategy.ID), fmt.Sprint(v.Strategy.CurrentVersionID)
	}
	mine, ver := makeStrategy(7)
	other, foreign := makeStrategy(8)
	makeStrategy(7)
	l := bufconn.Listen(1 << 20)
	g := grpc.NewServer()
	pb.RegisterStrategyServiceServer(g, server.NewStrategyServiceServer(&svc.ServiceContext{StrategySvc: fx.svc}))
	go g.Serve(l)
	defer g.Stop()
	conn, e := grpc.NewClient("passthrough:///local", grpc.WithTransportCredentials(insecure.NewCredentials()), grpc.WithContextDialer(func(context.Context, string) (net.Conn, error) { return l.Dial() }))
	if e != nil {
		t.Fatal(e)
	}
	defer conn.Close()
	scopes := []string{"strategy:read", "research:guide"}
	access := transport.Access{Strategy: pb.NewStrategyServiceClient(conn), Owner: 7, Active: true, Granted: scopes, Entitled: scopes, Secret: make([]byte, 32)}
	s := transport.ResearchServer(access)
	a, b := mcp.NewInMemoryTransports()
	ss, e := s.Connect(ctx, a, nil)
	if e != nil {
		t.Fatal(e)
	}
	defer ss.Close()
	cs, e := mcp.NewClient(&mcp.Implementation{Name: "fixture", Version: "1"}, nil).Connect(ctx, b, nil)
	if e != nil {
		t.Fatal(e)
	}
	defer cs.Close()
	call := func(name string, in map[string]any, wantError bool) map[string]any {
		t.Helper()
		out, e := cs.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: in})
		if e != nil || out.IsError != wantError {
			t.Fatal(name, e, out)
		}
		return out.StructuredContent.(map[string]any)
	}
	out := call("strategy_list", map[string]any{}, false)
	if out["count"] != float64(2) {
		t.Fatal(out)
	}
	for _, args := range []map[string]any{{"strategy_id": mine, "version_id": foreign}, {"strategy_id": other}, {"strategy_id": "999999"}} {
		denied := call("strategy_get", args, true)
		if denied["error"].(map[string]any)["code"] != "NOT_FOUND" {
			t.Fatal(denied)
		}
	}
	got := call("strategy_get", map[string]any{"strategy_id": mine, "version_id": ver}, false)
	if got["version_id"] != ver || got["current_version_id"] != ver {
		t.Fatal(got)
	}

	for _, q := range []string{"test", "plan"} {
		page := call("strategy_list", map[string]any{"query": q, "page": map[string]any{"limit": 1}}, false)
		second := call("strategy_list", map[string]any{"query": q, "page": map[string]any{"limit": 1, "cursor": page["next_cursor"]}}, false)
		if page["has_more"] != true || second["has_more"] != false || second["count"] != float64(1) {
			t.Fatal(page, second)
		}
	}
	draft := map[string]any{"title": "copy", "formula_profile": "tdx_daily_v1", "formula_text": "CLOSE > 2", "trading_plan": map[string]any{"version": 2, "entry_mode": "direct", "exit_mode": "external", "max_positions": 3, "position_mode": "equal", "buy_steps": []map[string]any{{"ratio": 1}}}}
	target := map[string]any{"mode": "copy", "source_strategy_id": mine, "source_version_id": ver, "expected_current_id": ver}
	preview := func() map[string]any {
		return call("strategy_preview", map[string]any{"target": target, "draft": draft}, false)
	}
	first := preview()
	if first["valid"] != true || len(first["sources"].(map[string]any)) != 7 || first["digest"] != preview()["digest"] || len(first["diff"].([]any)) == 0 {
		t.Fatal(first)
	}
	draft["buy_rule"] = "CLOSE>1"
	if preview()["valid"] != false {
		t.Fatal("direct plus buy expression accepted")
	}
	delete(draft, "buy_rule")
	plan := draft["trading_plan"].(map[string]any)
	plan["max_positions"] = 0
	if preview()["valid"] != false {
		t.Fatal("invalid positions")
	}
	plan["max_positions"] = 3
	plan["buy_steps"] = []map[string]any{{"ratio": 0.8}}
	if preview()["valid"] != false {
		t.Fatal("bad allocation")
	}
	delete(draft, "formula_text")
	if preview()["sources"].(map[string]any)["selection"] != "missing" {
		t.Fatal("missing field")
	}
	if call("strategy_list", map[string]any{}, false)["count"] != float64(2) {
		t.Fatal("preview wrote asset")
	}
	sourceID, _ := strconv.ParseInt(mine, 10, 64)
	updated, e := fx.svc.CreateVersion(ctx, st.CreateVersionRequest{StrategyID: sourceID, CallerID: 7, FormulaText: "CLOSE > 3"})
	if e != nil {
		t.Fatal(e)
	}
	old := call("strategy_get", map[string]any{"strategy_id": mine, "version_id": ver}, false)
	if old["is_current"] != false || old["current_version_id"] != fmt.Sprint(updated.Version.ID) || old["rules"].(map[string]any)["formula_text"] != "CLOSE > 1" {
		t.Fatal(old)
	}
	stale := call("strategy_preview", map[string]any{"target": target, "draft": draft}, true)
	if stale["error"].(map[string]any)["code"] != "BASE_CHANGED" {
		t.Fatal(stale)
	}

}
