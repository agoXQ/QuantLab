package handler

import (
	"net/http"
	"net/http/httptest"
	"testing"

	gatewaysvc "github.com/agoXQ/QuantLab/app/gateway/internal/svc"
	"github.com/gin-gonic/gin"
)

func TestBacktestListWhenServiceIsUnconfigured(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, tc := range []struct {
		name   string
		caller int64
		want   int
	}{
		{"anonymous", 0, http.StatusUnauthorized},
		{"authenticated", 42, http.StatusServiceUnavailable},
	} {
		t.Run(tc.name, func(t *testing.T) {
			router := gin.New()
			router.Use(func(c *gin.Context) { c.Set("gateway_caller_id", tc.caller) })
			h := NewHandler(&gatewaysvc.ServiceContext{})
			h.registerBacktests(router.Group("/api/v1"))
			result := httptest.NewRecorder()
			router.ServeHTTP(result, httptest.NewRequest(http.MethodGet, "/api/v1/backtests", nil))
			if result.Code != tc.want {
				t.Fatalf("expected %d, got %d: %s", tc.want, result.Code, result.Body.String())
			}
		})
	}
}
