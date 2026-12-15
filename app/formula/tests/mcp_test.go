package tests

import (
	"context"
	"net"
	"os"
	"strings"
	"testing"

	"github.com/agoXQ/QuantLab/app/formula/internal/server"
	"github.com/agoXQ/QuantLab/app/formula/internal/svc"
	"github.com/agoXQ/QuantLab/app/formula/pb"
	"github.com/agoXQ/QuantLab/app/mcp/interfaces/transport"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/test/bufconn"
)

func TestMCPFormula(t *testing.T) {
	ctx := context.Background()
	l := bufconn.Listen(1 << 20)
	g := grpc.NewServer()
	pb.RegisterFormulaServiceServer(g, server.NewFormulaServiceServer(&svc.ServiceContext{FormulaService: newService()}))
	go g.Serve(l)
	defer g.Stop()
	conn, e := grpc.NewClient("passthrough:///local", grpc.WithTransportCredentials(insecure.NewCredentials()), grpc.WithContextDialer(func(context.Context, string) (net.Conn, error) { return l.Dial() }))
	if e != nil {
		t.Fatal(e)
	}
	defer conn.Close()
	scopes := []string{"research:guide"}
	access := transport.Access{Formula: pb.NewFormulaServiceClient(conn), Secret: make([]byte, 32), Owner: 7, Active: true, Granted: scopes, Entitled: scopes}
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
	call := func(name string, in map[string]any) map[string]any {
		t.Helper()
		in["profile"] = "tdx_daily_v1"
		out, e := cs.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: in})
		if e != nil || out.IsError {
			t.Fatal(name, e, out)
		}
		return out.StructuredContent.(map[string]any)
	}
	one := call("formula_functions", map[string]any{"page": map[string]any{"limit": 1}})
	two := call("formula_functions", map[string]any{"page": map[string]any{"limit": 1, "cursor": one["next_cursor"]}})
	if one["next_cursor"] == "" || one["items"].([]any)[0].(map[string]any)["name"] == two["items"].([]any)[0].(map[string]any)["name"] {
		t.Fatal("invalid page")
	}
	fn := call("formula_functions", map[string]any{"name": "MA"})
	if fn["count"] != float64(1) {
		t.Fatal(fn)
	}
	expressions := []string{"CLOSE > MA(CLOSE,20)", "CLOSE > REF(HHV(HIGH,60),1)"}
	for _, name := range []string{"generation", "optimization"} {
		body, err := os.ReadFile("../../../distribution/skills/quantlab-formula-" + name + "/examples/window.md")
		if err != nil {
			t.Fatal(err)
		}
		for _, line := range strings.Split(string(body), "\n") {
			if strings.HasPrefix(line, "CLOSE > ") {
				expressions = append(expressions, line)
			}
		}
	}
	if len(expressions) != 5 {
		t.Fatal("missing example")
	}
	for _, expr := range expressions {
		out := call("formula_check", map[string]any{"purpose": "selection", "text": expr})
		if out["validate"] != "passed" || out["compile"] != "passed" {
			t.Fatal(out)
		}
	}
	out := call("formula_check", map[string]any{"purpose": "selection", "text": "CLOSE > ("})
	if out["validate"] != "failed" || out["compile"] != "skipped" {
		t.Fatal(out)
	}
}
