package transport

import (
	"context"
	"fmt"
	"github.com/agoXQ/QuantLab/app/mcp/contracts"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"slices"
	"sort"
)

type Access struct {
	Owner             int64
	Active            bool
	Granted, Entitled []string
	Remaining         *int
}

func (a Access) scopeList() []string {
	out := []string{}
	for _, s := range a.Granted {
		if slices.Contains(a.Entitled, s) && !slices.Contains(out, s) {
			out = append(out, s)
		}
	}
	sort.Strings(out)
	return out
}
func (a Access) allows(scopes ...string) bool {
	if !a.Active || a.Owner <= 0 {
		return false
	}
	for _, scope := range scopes {
		if !slices.Contains(a.Granted, scope) || !slices.Contains(a.Entitled, scope) {
			return false
		}
	}
	return true
}

type Capabilities struct {
	Hint          string            `json:"account_hint"`
	SchemaVersion string            `json:"schema_version"`
	Protocol      string            `json:"protocol"`
	GuideRevision string            `json:"guide_revision"`
	Scopes        []string          `json:"scopes"`
	Profiles      []string          `json:"profiles"`
	Available     []string          `json:"available"`
	Unavailable   map[string]string `json:"unavailable"`
	Remaining     *int              `json:"remaining"`
	MaxInputBytes int               `json:"max_input_bytes"`
}

// ResearchServer is scoped to one authenticated HTTP request. Never share a
// principal's discovery surface with another request.
func ResearchServer(a Access) *mcp.Server {
	srv := mcp.NewServer(&mcp.Implementation{Name: "quantlab", Version: "1.0.0"}, nil)
	if !a.allows() {
		return srv
	}
	catalog := contracts.Load()
	caps := Capabilities{Hint: fmt.Sprintf("***%02d", a.Owner%100), SchemaVersion: "1.0", Protocol: catalog.Protocol,
		GuideRevision: "unavailable", Scopes: a.scopeList(), Profiles: []string{"tdx_daily_v1"}, Available: []string{"capabilities"},
		Unavailable: map[string]string{}, Remaining: a.Remaining, MaxInputBytes: 256 << 10}
	for name, spec := range catalog.Tools {
		if slices.Contains(caps.Available, name) {
			continue
		}
		if !a.allows(spec.Scopes...) {
			caps.Unavailable[name] = "permission_required"
		} else {
			caps.Unavailable[name] = "not_enabled"
		}
	}
	mcp.AddTool(srv, &mcp.Tool{Name: "capabilities", Description: "核对当前账号、有效权限、工具可用性及任务额度。不会创建资产。", InputSchema: catalog.Tools["capabilities"].Input()},
		func(context.Context, *mcp.CallToolRequest, struct{}) (*mcp.CallToolResult, Capabilities, error) {
			return nil, caps, nil
		})
	return srv
}
