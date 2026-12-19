package transport

import (
	"context"
	bt "github.com/agoXQ/QuantLab/app/backtest/pb"
	"github.com/agoXQ/QuantLab/app/mcp/infrastructure/oauth"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"google.golang.org/grpc"
	"slices"
	"testing"
)

type grantRPC struct {
	bt.BacktestServiceClient
	kinds  []string
	outage bool
}

func (r *grantRPC) EvidencePermissions(context.Context, *bt.EvidencePermissionsRequest, ...grpc.CallOption) (*bt.EvidencePermissionsResponse, error) {
	if r.outage {
		return nil, context.DeadlineExceeded
	}
	return &bt.EvidencePermissionsResponse{Kinds: r.kinds}, nil
}
func TestDetailGrants(t *testing.T) {
	for _, scope := range []bool{false, true} {
		r := &grantRPC{}
		v := Access{Owner: 42, Active: true, Backtest: r, Store: &oauth.Store{}, Origin: "https://example.org", Principal: oauth.Principal{Owner: 42}}
		if scope {
			v.Granted = []string{"backtest:read"}
			v.Entitled = v.Granted
		}
		a, b := mcp.NewInMemoryTransports()
		ss, e := ResearchServer(v).Connect(t.Context(), a, nil)
		if e != nil {
			t.Fatal(e)
		}
		defer ss.Close()
		cs, e := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil).Connect(t.Context(), b, nil)
		if e != nil {
			t.Fatal(e)
		}
		defer cs.Close()
		keys := []string{"orders", "trades", "positions", "explanations"}
		r.outage = true
		for _, d := range v.detailGrants(t.Context()) {
			if d.Reason != "UNKNOWN" || d.Allowed != nil || !slices.Contains(d.Actions, "retry") {
				t.Fatal("outage reported as denial", d)
			}
		}
		r.outage = false
		for mask := 15; mask >= 0; mask-- {
			r.kinds = nil
			for i, k := range keys {
				if mask&(1<<i) != 0 {
					r.kinds = append(r.kinds, k)
				}
			}
			out, e := cs.CallTool(t.Context(), &mcp.CallToolParams{Name: "capabilities", Arguments: object{}})
			if e != nil || out.IsError {
				t.Fatal(e, out)
			}
			m, _ := out.StructuredContent.(map[string]any)["backtest_details"].(map[string]any)
			for _, k := range keys {
				d, _ := m[k].(map[string]any)
				granted := slices.Contains(r.kinds, k)
				if d["allowed"] != (scope && granted) || d["requires_platform_grant"] != !granted || d["required_scope"] != "backtest:read" {
					t.Fatalf("%d %s %v", mask, k, d)
				}
			}
		}
	}
}
