package transport

import (
	"context"
	"encoding/json"
	"github.com/agoXQ/QuantLab/app/formula/pb"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"google.golang.org/grpc"
	"reflect"
	"strings"
	"testing"
)

func connect(t *testing.T, s *mcp.Server) *mcp.ClientSession {
	t.Helper()
	ctx := context.Background()
	a, b := mcp.NewInMemoryTransports()
	ss, e := s.Connect(ctx, a, nil)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { ss.Close() })
	cs, e := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil).Connect(ctx, b, nil)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { cs.Close() })
	return cs
}
func TestGuideDiscovery(t *testing.T) {
	cs := connect(t, ResearchServer(Access{Owner: 42, Active: true, Granted: []string{"research:guide"}, Entitled: []string{"research:guide"}}))
	r, e := cs.ListResources(context.Background(), nil)
	if e != nil || len(r.Resources) != 7 {
		t.Fatalf("want 7 guide resources, got %v %v", r, e)
	}
	for _, item := range r.Resources {
		d, err := cs.ReadResource(context.Background(), &mcp.ReadResourceParams{URI: item.URI})
		if err != nil {
			t.Fatal(err)
		}
		var got map[string]any
		if json.Unmarshal([]byte(d.Contents[0].Text), &got) != nil {
			t.Fatal("invalid resource")
		}
		out, e := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: "research_guide", Arguments: map[string]any{"profile": profile, "topic": item.Name}})
		if e != nil || !reflect.DeepEqual(got, out.StructuredContent) {
			t.Fatal(item.Name, e, out)
		}
	}
	for _, args := range []object{{"profile": "quantlab_v1", "topic": "fees"}, {"profile": profile, "topic": "fees", "revision": "old"}, {"profile": profile, "topic": "missing"}} {
		out, e := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: "research_guide", Arguments: args})
		if e != nil || !out.IsError {
			t.Fatal("silent fallback", e)
		}
	}
}

type badCompiler struct{ pb.FormulaServiceClient }

func (badCompiler) Validate(context.Context, *pb.ValidateRequest, ...grpc.CallOption) (*pb.ValidateResponse, error) {
	return &pb.ValidateResponse{Valid: true, FormulaProfile: profile}, nil
}
func (badCompiler) Compile(context.Context, *pb.CompileRequest, ...grpc.CallOption) (*pb.CompileResponse, error) {
	return &pb.CompileResponse{Valid: false, FormulaProfile: profile, Error: "test compilation error"}, nil
}
func TestCheckBoundaries(t *testing.T) {
	a := Access{Owner: 44, Active: true, Granted: []string{"research:guide"}, Entitled: []string{"research:guide"}, Formula: badCompiler{}, Secret: make([]byte, 32)}
	cs := connect(t, ResearchServer(a))
	for _, v := range []struct{ profile, text, code string }{{profile, "CLOSE", ""}, {profile, strings.Repeat("x", 262145), "INVALID_FORMULA_SIZE"}, {"quantlab_v1", "CLOSE", "PROFILE_RETIRED"}} {
		out, e := cs.CallTool(t.Context(), &mcp.CallToolParams{Name: "formula_check", Arguments: object{"profile": v.profile, "text": v.text, "purpose": "selection"}})
		if e != nil {
			t.Fatal(e)
		}
		got := out.StructuredContent.(object)
		if v.code != "" {
			if !out.IsError || got["error"].(object)["code"] != v.code {
				t.Fatal("unexpected error")
			}
		} else if got["validate"] != "passed" || got["compile"] != "failed" || got["result_type"] != "unknown" || got["issues"].([]any)[0].(object)["position"] != nil {
			t.Fatal(got)
		}
	}
}
func TestHistoricalProfile(t *testing.T) {
	if versionProfile("") != "quantlab_v1" || versionProfile(profile) != profile {
		t.Fatal("legacy formula migrated silently")
	}
}

func TestResultWireBudget(t *testing.T) {
	for _, text := range []string{strings.Repeat("a", 270000), strings.Repeat("\"", 110000)} {
		out := result(object{"items": text})
		body, e := json.Marshal(out)
		if e != nil || len(body) > 512<<10 || !out.IsError {
			t.Fatalf("dual representation exceeds response budget: %d", len(body))
		}
		if out.StructuredContent.(object)["error"].(object)["next_action"] != "narrow_query" {
			t.Fatal("missing size recovery hint")
		}
	}
	out := failure("rid", "RESULT_TOO_LARGE", 0)
	if out.StructuredContent.(object)["error"].(object)["next_action"] != "narrow_query" {
		t.Fatal("missing RPC size hint")
	}
	if result(object{"items": strings.Repeat("a", 240000)}).IsError {
		t.Fatal("ordinary page rejected")
	}
}
