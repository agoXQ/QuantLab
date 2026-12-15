package main

import (
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/agoXQ/QuantLab/app/mcp/infrastructure/oauth"
	"github.com/agoXQ/QuantLab/app/mcp/interfaces/transport"
)

func TestRecoveryHTTP(t *testing.T) {
	for _, tc := range []struct {
		enabled, recovery                     bool
		challenge, metadata, register, revoke int
	}{
		{false, false, 404, 404, 404, 404},
		{true, false, 401, 200, 400, 400},
		{true, true, 404, 404, 404, 400},
	} {
		h := routesFor(transport.Config{Enabled: tc.enabled, Resource: "https://ql.example/mcp"}, oauth.Store{}, tc.recovery)
		for _, req := range []struct {
			method, path string
			want         int
		}{
			{"POST", "/mcp", tc.challenge}, {"GET", "/.well-known/oauth-authorization-server", tc.metadata},
			{"POST", "/oauth/register", tc.register}, {"POST", "/oauth/revoke", tc.revoke},
		} {
			// Malformed forms exercise routing without touching a database.
			r := httptest.NewRequest(req.method, req.path, strings.NewReader("token=a&token=b"))
			r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			if w.Code != req.want {
				t.Errorf("enabled=%v recovery=%v %s status %d, want %d", tc.enabled, tc.recovery, req.path, w.Code, req.want)
			}
		}
	}
}
