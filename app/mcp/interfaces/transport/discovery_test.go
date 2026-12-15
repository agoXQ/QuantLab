package transport

import (
	"context"
	"fmt"
	"github.com/agoXQ/QuantLab/app/mcp/infrastructure/oauth"
	userpb "github.com/agoXQ/QuantLab/app/user/pb"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"
	"testing"
)

func TestDiscovery(t *testing.T) {
	ctx := context.Background()
	s := ResearchServer(Access{Owner: 42, Active: true, Granted: []string{"strategy:write", "research:guide"}, Entitled: []string{"research:guide"}})
	a, b := mcp.NewInMemoryTransports()
	ss, e := s.Connect(ctx, a, nil)
	if e != nil {
		t.Fatal(e)
	}
	defer ss.Close()
	cs, e := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil).Connect(ctx, b, nil)
	if e != nil {
		t.Fatal(e)
	}
	defer cs.Close()
	tools, e := cs.ListTools(ctx, nil)
	if e != nil || len(tools.Tools) != 2 || tools.Tools[1].Name != "research_guide" || tools.Tools[0].Name != "capabilities" {
		t.Fatalf("expected capabilities, got %v %v", tools, e)
	}
	out, e := cs.CallTool(ctx, &mcp.CallToolParams{Name: "capabilities", Arguments: map[string]any{}})
	if e != nil || out.IsError {
		t.Fatal(e)
	}
	data := out.StructuredContent.(map[string]any)
	if data["account_hint"] != "***42" || len(data["scopes"].([]any)) != 1 {
		t.Fatal(data)
	}
}
func TestAccess(t *testing.T) {
	a := Access{Owner: 42, Active: true, Granted: []string{"a", "b"}, Entitled: []string{"a", "c"}}
	if !a.allows("a") || a.allows("a", "b") || a.allows("c") {
		t.Fatal("invalid permission intersection")
	}
	a.Active = false
	if a.allows() {
		t.Fatal("inactive account")
	}
}

type accounts struct {
	userpb.UserServiceClient
	status int32
	owner  int64
}

func (a accounts) GetUser(ctx context.Context, in *userpb.GetUserRequest, _ ...grpc.CallOption) (*userpb.GetUserResponse, error) {
	md, _ := metadata.FromOutgoingContext(ctx)
	if in.UserId != 42 || len(md.Get("x-user-id")) != 1 || md.Get("x-user-id")[0] != "42" || len(md.Get("authorization")) != 0 {
		return nil, fmt.Errorf("wrong identity")
	}
	return &userpb.GetUserResponse{User: &userpb.User{Id: a.owner, Status: a.status}}, nil
}
func TestAccountGuard(t *testing.T) {
	p := oauth.Principal{Owner: 42, Scopes: []string{"research:guide", "strategy:read"}}
	ctx := metadata.NewOutgoingContext(context.Background(), metadata.Pairs("authorization", "untrusted", "x-user-id", "73"))
	for _, v := range []accounts{{owner: 42, status: 1}, {owner: 73, status: 1}, {owner: 42, status: 2}} {
		a, e := verifyAccount(ctx, v, p)
		if e != nil || a.allows("research:guide") != (v.owner == 42 && v.status == 1) || a.allows("strategy:read") {
			t.Fatal(a, e)
		}
	}
}
