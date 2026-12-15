package handler

import (
	"github.com/agoXQ/QuantLab/app/gateway/internal/svc"
	"github.com/gin-gonic/gin"
	"net/http/httptest"
	"testing"
)

func TestMCPRequiresWebsiteSession(t *testing.T) {
	r := gin.New()
	NewHandler(&svc.ServiceContext{}).RegisterAll(r.Group("/api/v1"))
	for _, route := range []struct{ method, path string }{{"GET", "consents/a"}, {"POST", "consents/a/decision"}, {"GET", "grants"}, {"POST", "grants/a/revoke"}} {
		req := httptest.NewRequest(route.method, "/api/v1/mcp/"+route.path, nil)
		req.Header.Set("X-User-Id", "42")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != 401 {
			t.Errorf("want 401 for %s got %d", route.path, w.Code)
		}
	}
}
