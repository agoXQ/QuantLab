package handler

import (
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/agoXQ/QuantLab/app/gateway/internal/svc"
)

func TestForwardRoutes(t *testing.T) {
	t.Setenv("FORWARD_ENABLED", "true")
	r := gin.New()
	h := NewHandler(&svc.ServiceContext{})
	h.RegisterAll(r.Group("/api/v1"))
	for path, code := range map[string]int{"admin/seasons": 401, "admin/seasons/request": 401, "accounts": 401, "accounts/1/orders": 401, "seasons": 503, "seasons/1/board": 503} {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest("GET", "/api/v1/forward/"+path, nil))
		if w.Code != code {
			t.Errorf("%s got %d want %d", path, w.Code, code)
		}
	}
}

func TestForwardOff(t *testing.T) {
	t.Setenv("FORWARD_ENABLED", "false")
	r := gin.New()
	NewHandler(&svc.ServiceContext{}).registerForward(r.Group("/api/v1"))
	if len(r.Routes()) != 0 {
		t.Fatal("disabled gateway mounted forward routes")
	}
}
