package handler

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/agoXQ/QuantLab/app/gateway/internal/svc"
)

func TestWorkspaceRankingUnavailable(t *testing.T) {
	router := gin.New()
	NewHandler(&svc.ServiceContext{}).registerRankings(router.Group("/api/v1"))
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest("GET", "/api/v1/rankings?type=1&period=6", nil))
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("unconfigured ranking service: got %d, want 503", rec.Code)
	}
}
