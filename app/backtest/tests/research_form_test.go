//go:build integration

package tests

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/agoXQ/QuantLab/app/mcp/interfaces/transport"
	sp "github.com/agoXQ/QuantLab/app/strategy/pb"
	"github.com/google/uuid"
	"github.com/modelcontextprotocol/go-sdk/jsonrpc"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"google.golang.org/grpc"
)

func verifyForms(t *testing.T, h *researchHTTPS, conn *grpc.ClientConn) {
	type obj = map[string]any
	ctx := t.Context()
	var prompts atomic.Int32
	answers := []*mcp.ElicitResult{
		{Action: "decline"}, {Action: "cancel"}, {Action: "accept", Content: obj{"approve": false}},
		{Action: "accept", Content: obj{"approve": true}}, {Action: "accept", Content: obj{"approve": true}}, {Action: "accept", Content: obj{"approve": true}},
	}
	opts := &mcp.ClientOptions{ElicitationHandler: func(_ context.Context, r *mcp.ElicitRequest) (*mcp.ElicitResult, error) {
		i := int(prompts.Add(1)) - 1
		if i == len(answers) {
			return nil, &jsonrpc.Error{Code: jsonrpc.CodeMethodNotFound, Message: "unsupported"}
		}
		if i > len(answers) {
			t.Error("duplicate prompt")
			return &mcp.ElicitResult{Action: "cancel"}, nil
		}
		if r.Params.Mode != "form" || !strings.Contains(r.Params.Message, "CLOSE") || !strings.Contains(r.Params.Message, "私有") {
			t.Error("missing private preview")
		}
		var key string
		e := h.store.DB.QueryRow("SELECT command_id FROM mcp.operations WHERE grant_id=$1 AND state='awaiting_confirmation'", h.principal.Grant).Scan(&key)
		if e != nil {
			t.Error("missing durable intent", e)
		} else if _, e = h.store.Intent(ctx, h.principal.Owner, key, nil, ""); e == nil {
			t.Error("web could read a form intent")
		}
		return answers[i], nil
	}}
	client := &http.Client{Transport: localBearer{h.server.Client().Transport, h.store.Resource, h.access}, Timeout: 10 * time.Second}
	connect := func() *mcp.ClientSession {
		cs, e := mcp.NewClient(&mcp.Implementation{Name: "local-form", Version: "1"}, opts).Connect(ctx, &mcp.StreamableClientTransport{Endpoint: h.store.Resource, HTTPClient: client, MaxRetries: -1, DisableStandaloneSSE: true}, nil)
		check(t, e)
		t.Cleanup(func() { cs.Close() })
		return cs
	}
	cs := connect()
	if !strings.HasPrefix(cs.ID(), "qlf-") {
		t.Error("no form session")
	}
	call := func(name string, in obj) obj {
		t.Helper()
		r, e := cs.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: in})
		check(t, e)
		if r.IsError {
			t.Fatal(name, r.StructuredContent)
		}
		return r.StructuredContent.(obj)
	}
	var saved obj
	for i, mode := range []string{"new", "new", "new", "new", "copy", "append", "new"} {
		target := obj{"mode": mode}
		if mode != "new" {
			target["source_strategy_id"] = saved["strategy_id"]
			target["source_version_id"] = saved["version_id"]
			target["expected_current_id"] = saved["version_id"]
		}
		draft := obj{"title": "Form " + mode, "formula_profile": "tdx_daily_v1", "formula_text": "CLOSE > " + strconv.Itoa(1+i), "trading_plan": obj{"version": 2, "entry_mode": "direct", "exit_mode": "external", "max_positions": 3, "position_mode": "equal", "buy_steps": []obj{{"ratio": 1}}}}
		if mode == "append" {
			draft["title"] = "Form copy"
		}
		args := obj{"draft": draft, "target": target}
		view := call("strategy_preview", args)
		id := uuid.NewString()
		args["operation_id"] = id
		args["digest"] = view["digest"]
		got := call("strategy_save", args)
		if i == len(answers) {
			if got["confirm_url"] != h.server.URL+"/mcp/confirm/"+got["request_id"].(string) || got["state"] != "awaiting_confirmation" {
				t.Fatal("method not found must switch the same operation to web", got)
			}
			key := got["request_id"].(string)
			if _, e := h.store.ResolveForm(ctx, h.principal, key, view["digest"].(string), "APPROVE"); e == nil {
				t.Fatal("late form accepted after fallback")
			}
			no := false
			denied, e := h.store.Intent(ctx, h.principal.Owner, key, &no, view["digest"].(string))
			check(t, e)
			if denied.State != "rejected" {
				t.Fatal(denied.State)
			}
			continue
		}
		if got["confirm_url"] != nil || prompts.Load() != int32(i+1) {
			t.Fatal("expected exactly one in-client prompt", got["state"])
		}
		if i < 3 {
			if got["state"] != "rejected" || got["reason"] != []string{"DECLINED", "CANCELLED", "DECLINED"}[i] {
				t.Fatal("unapproved form accepted", got)
			}
		} else {
			if got["state"] != "accepted" {
				t.Fatal(got)
			}
			check(t, transport.DispatchOne(ctx, h.store, sp.NewStrategyServiceClient(conn)))
			if i == 3 {
				// Lose the tool session after submission, then recover by original ID.
				check(t, cs.Close())
				cs = connect()
			}
			saved = call("operation_get", obj{"operation_id": id})
			if saved["state"] != "succeeded" || saved["version_id"] == nil {
				t.Fatal(saved)
			}
		}
		if replay := call("strategy_save", args); replay["request_id"] != got["request_id"] || prompts.Load() != int32(i+1) {
			t.Fatal("replay changed operation")
		}
	}
	var exact bool
	check(t, h.store.DB.QueryRowContext(ctx, `SELECT
 (SELECT count(*)=2 FROM strategy WHERE author_id=$1 AND title LIKE 'Form %') AND
 (SELECT count(*)=3 FROM strategy_version v JOIN strategy s ON v.strategy_id=s.id WHERE s.author_id=$1 AND s.title LIKE 'Form %') AND
 (SELECT count(*)=0 FROM mcp.operations WHERE grant_id=$2 AND state NOT IN ('succeeded','rejected'))`, h.principal.Owner, h.principal.Grant).Scan(&exact))
	if !exact {
		t.Fatal("unexpected number of dialog saves or unfinished intents")
	}
	t.Log("form decisions verified: two private strategies, three versions, no pending commands")
}
