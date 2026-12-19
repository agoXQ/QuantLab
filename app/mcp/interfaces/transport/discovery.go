package transport

import (
	"context"
	"fmt"
	bt "github.com/agoXQ/QuantLab/app/backtest/pb"
	"github.com/agoXQ/QuantLab/app/formula/pb"
	"github.com/agoXQ/QuantLab/app/mcp/contracts"
	"github.com/agoXQ/QuantLab/app/mcp/infrastructure/oauth"
	strategy "github.com/agoXQ/QuantLab/app/strategy/pb"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"slices"
	"sort"
)

type Access struct {
	Dialog            bool
	Backtest          bt.BacktestServiceClient
	StopCompare       bool
	StopRuns          bool
	Store             *oauth.Store
	Principal         oauth.Principal
	Origin            string
	DrainOnly         bool
	Strategy          strategy.StrategyServiceClient
	Formula           pb.FormulaServiceClient
	Secret            []byte
	Middleware        mcp.Middleware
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
	BacktestDetails map[string]DetailGrant `json:"backtest_details"`
	Hint            string                 `json:"account_hint"`
	SchemaVersion   string                 `json:"schema_version"`
	Protocol        string                 `json:"protocol"`
	GuideRevision   string                 `json:"guide_revision"`
	Scopes          []string               `json:"scopes"`
	Profiles        []string               `json:"profiles"`
	Available       []string               `json:"available"`
	Unavailable     map[string]string      `json:"unavailable"`
	Remaining       *int                   `json:"remaining"`
	MaxInputBytes   int                    `json:"max_input_bytes"`
}

// ResearchServer builds a discovery surface for one authenticated principal.
func ResearchServer(a Access) *mcp.Server {
	return researchServer(a, nil)
}
func researchServer(a Access, opts *mcp.ServerOptions) *mcp.Server {
	srv := mcp.NewServer(&mcp.Implementation{Name: "quantlab", Version: "1.0.0"}, opts)
	if !a.allows() {
		return srv
	}
	if a.Middleware != nil {
		srv.AddReceivingMiddleware(a.Middleware)
	}
	catalog := contracts.Load()
	// The SDK also supports older revisions. Offer the one revision accepted
	// by the HTTP endpoint so clients can agree or stop at initialize.
	srv.AddReceivingMiddleware(func(next mcp.MethodHandler) mcp.MethodHandler {
		return func(ctx context.Context, method string, req mcp.Request) (mcp.Result, error) {
			out, err := next(ctx, method, req)
			if init, ok := out.(*mcp.InitializeResult); ok && init != nil && err == nil {
				init.ProtocolVersion = catalog.Protocol
			}
			return out, err
		}
	})
	caps := Capabilities{Hint: fmt.Sprintf("***%02d", a.Owner%100), SchemaVersion: "1.0", Protocol: catalog.Protocol,
		GuideRevision: "unavailable", Scopes: a.scopeList(), Profiles: []string{"tdx_daily_v1"}, Available: []string{"capabilities"},
		Unavailable: map[string]string{}, Remaining: a.Remaining, MaxInputBytes: 256 << 10}
	if a.allows("research:guide") {
		if a.Strategy != nil {
			register(srv, catalog, "strategy_preview", "预览七项规则与私有保存影响。先用 research_guide 的 strategy 主题获取完整交易计划 V2 示例。引用既有版本还需 strategy:read。无持久化。", a.preview)
			caps.Available = append(caps.Available, "strategy_preview")
		}
		if a.Store != nil && a.Strategy != nil && a.allows("strategy:write") && a.Owner == a.Principal.Owner && a.Origin != "" {
			if !a.DrainOnly {
				caps.Available = append(caps.Available, "strategy_save")
				register(srv, catalog, "strategy_save", "保存私有策略。优先由客户端表单逐次确认，仅返回 confirm_url 时请用户打开网页。拒绝或取消后停止，断线用原 operation_id 查单。", a.save)
			}

		}
		addGuide(srv, catalog)
		if a.Formula != nil && len(a.Secret) >= 32 {
			addFormula(srv, catalog, a)
			caps.Available = append(caps.Available, "formula_functions", "formula_check")
		}
		caps.GuideRevision = revision
		caps.Available = append(caps.Available, "research_guide")
	}
	if a.allows("strategy:read") && a.Strategy != nil && len(a.Secret) >= 32 {
		addStrategy(srv, catalog, a)
		caps.Available = append(caps.Available, "strategy_get", "strategy_list")
	}
	a.addCompute(srv, catalog, &caps)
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
		func(ctx context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, Capabilities, error) {
			fresh := caps
			fresh.BacktestDetails = a.detailGrants(ctx)
			if a.Dialog && a.Backtest != nil && a.allows("backtest:run") {
				fresh.Remaining = nil
				if n, err := a.Store.Balance(ctx, a.Principal); err == nil {
					fresh.Remaining = &n
				}
			}
			return nil, fresh, nil
		})
	return srv
}
