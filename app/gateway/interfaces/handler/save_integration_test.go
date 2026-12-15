//go:build integration

package handler

import (
	"context"
	"database/sql"
	"fmt"
	"github.com/agoXQ/QuantLab/app/gateway/internal/svc"
	"github.com/agoXQ/QuantLab/app/mcp/infrastructure/oauth"
	"github.com/agoXQ/QuantLab/app/mcp/interfaces/control"
	"github.com/agoXQ/QuantLab/app/mcp/interfaces/transport"
	cp "github.com/agoXQ/QuantLab/app/mcp/pb"
	pg "github.com/agoXQ/QuantLab/app/strategy/infrastructure/repository/postgres"
	"github.com/agoXQ/QuantLab/app/strategy/pb"
	"github.com/agoXQ/QuantLab/app/strategy/testsupport"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/test/bufconn"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"testing"
)

type loseReply struct {
	pb.StrategyServiceClient
	commits int
}

func (l *loseReply) CommitPrivateVersion(ctx context.Context, in *pb.PrivateCommand, opts ...grpc.CallOption) (*pb.CommandResult, error) {
	l.commits++
	r, e := l.StrategyServiceClient.CommitPrivateVersion(ctx, in, opts...)
	if e == nil && r.State == "committed" {
		return nil, io.ErrUnexpectedEOF
	}
	return r, e
}
func TestSaveRecovery(t *testing.T) {
	ctx := t.Context()
	must := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	t.Setenv("MCP_SAVE_SECRET", strings.Repeat("m", 32))
	if os.Getenv("MCP_TEST_DSN") == "" {
		t.Skip("run app/mcp/test-postgres.sh against an isolated database")
	}
	db, e := sql.Open("postgres", os.Getenv("MCP_TEST_DSN"))
	must(e)
	defer db.Close()
	s := oauth.Store{DB: db, Secret: []byte(strings.Repeat("s", 32)), Resource: "https://ql.example/mcp"}
	must(s.Migrate())
	must(pg.EnsureSchema(ctx, db))
	must(s.Register("e2e", "https://host.example/cb"))
	scopes := []string{"research:guide", "strategy:write"}
	p := oauth.Principal{Owner: 725, Client: "e2e", Grant: uuid.NewString(), Scopes: scopes}
	_, e = db.Exec("INSERT INTO mcp.grants(id,owner_id,client_id,resource,scopes,expires_at) VALUES($1,725,'e2e',$2,'{research:guide,strategy:write}',now()+interval '1 hour')", p.Grant, s.Resource)
	must(e)
	l := bufconn.Listen(1 << 20)
	g := grpc.NewServer()
	pb.RegisterStrategyServiceServer(g, testsupport.Strategies(db))
	cp.RegisterMCPControlServer(g, &control.Service{Store: s})
	go g.Serve(l)
	defer g.Stop()
	conn, e := grpc.NewClient("passthrough:///local", grpc.WithTransportCredentials(insecure.NewCredentials()), grpc.WithContextDialer(func(context.Context, string) (net.Conn, error) { return l.Dial() }))
	must(e)
	defer conn.Close()
	client := pb.NewStrategyServiceClient(conn)
	if _, e = client.CommitPrivateVersion(ctx, &pb.PrivateCommand{CommandId: uuid.NewString()}); e == nil {
		t.Fatal("unsigned command")
	}
	srv := transport.ResearchServer(transport.Access{Strategy: client, Store: &s, Principal: p, Origin: "https://ql.example", Owner: p.Owner, Active: true, Granted: scopes, Entitled: scopes})
	a, b := mcp.NewInMemoryTransports()
	ss, e := srv.Connect(ctx, a, nil)
	must(e)
	defer ss.Close()
	cs, e := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil).Connect(ctx, b, nil)
	must(e)
	defer cs.Close()
	type obj = map[string]any
	call := func(name string, args obj) obj {
		t.Helper()
		r, e := cs.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: args})
		must(e)
		if r.IsError {
			t.Fatal(name, r.StructuredContent)
		}
		return r.StructuredContent.(obj)
	}
	args := obj{"draft": obj{"title": "browser test", "formula_profile": "tdx_daily_v1", "formula_text": "CLOSE > 5", "trading_plan": obj{"version": 2, "entry_mode": "direct", "exit_mode": "external", "max_positions": 3, "position_mode": "equal", "buy_steps": []obj{{"ratio": 1}}}}, "target": obj{"mode": "new"}}
	view := call("strategy_preview", args)
	if view["valid"] != true {
		t.Fatal(view)
	}
	id := uuid.NewString()
	args["operation_id"] = id
	args["digest"] = view["digest"]
	bad := func(code string) {
		r, e := cs.CallTool(ctx, &mcp.CallToolParams{Name: "strategy_save", Arguments: args})
		must(e)
		if !r.IsError || r.StructuredContent.(obj)["error"].(obj)["code"] != code {
			t.Fatalf("expected %s got %v", code, r)
		}
	}
	args["approve"] = true
	bad("INVALID_INPUT")
	delete(args, "approve")
	args["digest"] = "forged"
	bad("BASE_CHANGED")
	args["digest"] = view["digest"]
	pending := call("strategy_save", args)
	args["digest"] = "changed"
	bad("IDEMPOTENCY_CONFLICT")
	args["digest"] = view["digest"]
	key := pending["request_id"].(string)
	if pending["state"] != "awaiting_confirmation" {
		t.Fatal(pending)
	}
	paused := control.Service{Store: s, StopSaves: true}
	subject := &cp.Subject{Owner: p.Owner, Id: key}
	if _, err := paused.DecideIntent(ctx, &cp.IntentDecision{Subject: subject, Approve: true, Digest: view["digest"].(string)}); err == nil {
		t.Fatal("old confirmation accepted after saves stopped")
	}
	if state, err := paused.GetIntent(ctx, subject); err != nil || state.State != "awaiting_confirmation" {
		t.Fatal("pending state changed during rollback", err)
	}
	router := gin.New()
	api := router.Group("/api/v1", func(c *gin.Context) { c.Set("gateway_caller_id", p.Owner) })
	mountControl(api, cp.NewMCPControlClient(conn), "https://ql.example")
	h := NewHandler(&svc.ServiceContext{Strategy: client})
	api.GET("/strategies/versions/:vid", h.strategyGetVersion)
	web := httptest.NewServer(router)
	defer web.Close()
	browse := func(path string) {
		cmd := exec.CommandContext(ctx, "node", "scripts/mcp.save.mjs", web.URL, path)
		cmd.Dir = os.Getenv("MCP_BROWSER_ROOT")
		if out, e := cmd.CombinedOutput(); e != nil {
			t.Fatal(string(out), e)
		}
	}
	for _, tc := range []struct {
		origin, body string
		code         int
	}{
		{"https://other.example", `{"approve":true,"digest":"x"}`, 403},
		{"https://ql.example", `{"approve":true,"digest":"x","owner":725}`, 400},
		{"https://ql.example", `{"approve":true,"digest":"x"}`, 409},
	} {
		req := httptest.NewRequest("POST", "/api/v1/mcp/intents/"+key+"/decision", strings.NewReader(tc.body))
		req.Header.Set("Origin", tc.origin)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-QuantLab-Control", "1")
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		if w.Code != tc.code {
			t.Fatal(w.Code, tc.code)
		}
	}
	if os.Getenv("MCP_BROWSER_ROOT") != "" {
		browse("/mcp/confirm/" + key)
	} else {
		req := httptest.NewRequest("POST", "/api/v1/mcp/intents/"+key+"/decision", strings.NewReader(fmt.Sprintf(`{"approve":true,"digest":"%s"}`, view["digest"])))
		req.Header.Set("Origin", "https://ql.example")
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-QuantLab-Control", "1")
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		if w.Code != 200 {
			t.Fatal(w.Code, w.Body.String())
		}
	}
	if state, err := paused.DecideIntent(ctx, &cp.IntentDecision{Subject: subject, Approve: true, Digest: view["digest"].(string)}); err != nil || state.State != "accepted" {
		t.Fatal("accepted decision lost during rollback", err)
	}
	worker := &loseReply{StrategyServiceClient: client}
	must(transport.DispatchOne(ctx, s, worker))
	op := func() obj { return call("operation_get", obj{"operation_id": id}) }
	if r := op(); r["state"] != "reconciling" {
		t.Fatal(r)
	}
	_, e = db.Exec("UPDATE mcp.operations SET due=now() WHERE command_id=$1", key)
	must(e)
	must(transport.DispatchOne(ctx, s, worker))
	saved := op()
	if saved["state"] != "succeeded" || worker.commits != 1 || call("strategy_save", args)["version_id"] != saved["version_id"] {
		t.Fatal(saved, worker.commits)
	}
	var count int
	must(db.QueryRow(`SELECT count(*) FROM strategy s JOIN strategy_version v ON s.id=v.strategy_id
 JOIN strategy_version_source x ON x.version_id=v.id JOIN strategy_event_outbox ev ON ev.event_id=x.command_id
 WHERE s.author_id=725 AND s.visibility='PRIVATE' AND x.mode='new' AND x.command_id=$1 AND s.current_version_id=v.id AND v.id=$2`, key, saved["version_id"]).Scan(&count))
	if count != 1 {
		t.Fatal(count)
	}
	w := httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/strategies/versions/"+saved["version_id"].(string), nil))
	if w.Code != 200 || !strings.Contains(w.Body.String(), "CLOSE") {
		t.Fatal(w.Body.String())
	}
	if os.Getenv("MCP_BROWSER_ROOT") != "" {
		browse(strings.TrimPrefix(saved["url"].(string), "https://ql.example"))
	}
	args["operation_id"] = uuid.NewString()
	second := call("strategy_save", args)
	declined, err := paused.DecideIntent(ctx, &cp.IntentDecision{Subject: &cp.Subject{Owner: p.Owner, Id: second["request_id"].(string)}, Digest: view["digest"].(string)})
	if err != nil || declined.State != "rejected" || declined.Reason != "DECLINED" {
		t.Fatal("decline unavailable during rollback", err)
	}
}
