package transport

import (
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestIngress(t *testing.T) {
	for _, tc := range []struct {
		name, path, origin, version string
		enabled, auth               bool
		want                        int
		contains                    string
	}{
		{"off", "/mcp", "", "", false, false, 404, ""},
		{"challenge", "/mcp", "", "", true, false, 401, "resource_metadata"},
		{"origin", "/mcp", "https://bad.example", "", true, true, 403, ""},
		{"bad version", "/mcp", "", "wrong", true, true, 400, ""},
		{"metadata", "/.well-known/oauth-protected-resource/mcp", "", "", true, false, 200, "https://ql.example/mcp"},
		{"issuer", "/.well-known/oauth-authorization-server", "", "", true, false, 200, "S256"},
		{"initialize", "/mcp", "https://ql.example", "2025-11-25", true, true, 200, "2025-11-25"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := Config{Enabled: tc.enabled, Resource: "https://ql.example/mcp", Issuer: "https://ql.example", Origin: "https://ql.example"}
			if tc.auth {
				c.Auth = func(h http.Handler) http.Handler { return h }
			}
			h := Handler(c, mcp.NewServer(&mcp.Implementation{Name: "quantlab", Version: "1"}, nil))
			req := httptest.NewRequest("POST", tc.path, strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-11-25","clientInfo":{"name":"test","version":"1"},"capabilities":{}}}`))
			if tc.path != "/mcp" {
				req.Method = "GET"
			}
			if tc.auth {
				req.Header.Set("Authorization", "Bearer fixture")
			}
			req.Header.Set("Origin", tc.origin)
			req.Header.Set("MCP-Protocol-Version", tc.version)
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Accept", "application/json, text/event-stream")
			w := httptest.NewRecorder()
			h.ServeHTTP(w, req)
			if w.Code != tc.want || !strings.Contains(w.Header().Get("WWW-Authenticate")+w.Body.String(), tc.contains) {
				t.Errorf("got %d %s", w.Code, w.Body.String())
			}
		})
	}
}
