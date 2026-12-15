// Package transport serves the stateless MCP boundary. User state lives outside the SDK.
package transport

import (
	"encoding/json"
	bt "github.com/agoXQ/QuantLab/app/backtest/pb"
	"github.com/agoXQ/QuantLab/app/formula/pb"
	"github.com/agoXQ/QuantLab/app/mcp/contracts"
	strategy "github.com/agoXQ/QuantLab/app/strategy/pb"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"net/http"
	"strings"
)

type Config struct {
	Backtest                 bt.BacktestServiceClient
	StopCompare              bool
	StopRuns                 bool
	DrainOnly                bool
	SaveEnabled              bool
	Strategy                 strategy.StrategyServiceClient
	Formula                  pb.FormulaServiceClient
	Enabled                  bool
	Resource, Issuer, Origin string
	Auth                     func(http.Handler) http.Handler
}

func metadataDocument(doc map[string]any) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(doc)
	}
}
func Handler(c Config, server *mcp.Server) http.Handler {
	if !c.Enabled {
		return http.NotFoundHandler()
	}
	routes := http.NewServeMux()
	scopes := []string{"research:guide", "strategy:read", "strategy:write", "backtest:read", "backtest:run"}
	const resourcePath = "/.well-known/oauth-protected-resource/mcp"
	routes.HandleFunc("GET "+resourcePath, metadataDocument(map[string]any{
		"resource": c.Resource, "authorization_servers": []string{c.Issuer}, "scopes_supported": scopes,
	}))
	routes.HandleFunc("GET /.well-known/oauth-authorization-server", metadataDocument(map[string]any{
		"registration_endpoint": c.Issuer + "/oauth/register", "issuer": c.Issuer, "authorization_endpoint": c.Issuer + "/oauth/authorize", "token_endpoint": c.Issuer + "/oauth/token", "revocation_endpoint": c.Issuer + "/oauth/revoke", "code_challenge_methods_supported": []string{"S256"}, "response_types_supported": []string{"code"}, "grant_types_supported": []string{"authorization_code", "refresh_token"}, "token_endpoint_auth_methods_supported": []string{"none"}, "scopes_supported": scopes,
	}))
	var protected http.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusUnauthorized) })
	if c.Auth != nil {
		protected = c.Auth(mcp.NewStreamableHTTPHandler(func(r *http.Request) *mcp.Server {
			if a, ok := r.Context().Value(verifiedKey{}).(Access); ok {
				a.Formula = c.Formula
				a.Backtest = c.Backtest
				a.StopRuns = c.StopRuns
				a.StopCompare = c.StopCompare
				if c.Backtest != nil && a.Store != nil {
					a.Entitled = append(a.Entitled, "backtest:read", "backtest:run", "strategy:read")
					if a.allows("backtest:run") {
						if n, e := a.Store.Balance(r.Context(), a.Principal); e == nil {
							a.Remaining = &n
						} else {
							a.StopRuns = true
						}
					}
				}
				a.Strategy = c.Strategy
				a.Origin = c.Origin
				a.DrainOnly = c.DrainOnly
				if (c.SaveEnabled || c.DrainOnly) && a.Strategy != nil {
					a.Entitled = append(a.Entitled, "strategy:write")
				}
				if a.Strategy != nil {
					a.Entitled = append(a.Entitled, "strategy:read")
				}
				return ResearchServer(a)
			}
			return server
		}, &mcp.StreamableHTTPOptions{Stateless: true, JSONResponse: true}))
	}
	catalog := contracts.Load()
	routes.HandleFunc("/mcp", func(w http.ResponseWriter, r *http.Request) {
		if origins := r.Header.Values("Origin"); len(origins) > 1 || len(origins) == 1 && origins[0] != "" && origins[0] != c.Origin {
			http.Error(w, "origin denied", 403)
			return
		}
		if r.Method != "POST" {
			w.Header().Set("Allow", "POST")
			w.WriteHeader(405)
			return
		}
		if v := r.Header.Get("MCP-Protocol-Version"); v != "" && catalog.CheckVersion(v) != nil {
			http.Error(w, "unsupported protocol version", 400)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		if c.Auth == nil || !strings.HasPrefix(r.Header.Get("Authorization"), "Bearer ") {
			w.Header().Set("WWW-Authenticate", `Bearer resource_metadata="`+strings.TrimSuffix(c.Resource, "/mcp")+resourcePath+`"`)
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 256<<10)
		protected.ServeHTTP(w, r)
	})
	return routes
}
