package handler

import (
	"github.com/agoXQ/QuantLab/app/gateway/internal/svc"
	"github.com/gin-gonic/gin"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestBreadthRoutes(t *testing.T) {
	r := gin.New()
	NewHandler(&svc.ServiceContext{}).registerMarketDashboards(r.Group("/markets"))
	for _, path := range []string{"/markets/breadth", "/markets/breadth/details"} {
		for _, tc := range []struct {
			body string
			want int
		}{{`{"scope":"watchlist","date":"2025-01-04"}`, 401}, {`{"owner":42}`, 400}} {
			w := httptest.NewRecorder()
			req := httptest.NewRequest("POST", path, strings.NewReader(tc.body))
			req.Header.Set("Authorization", "Bearer invalid")
			r.ServeHTTP(w, req)
			if w.Code != tc.want {
				t.Errorf("%s: want %d got %d", path, tc.want, w.Code)
			}
		}
	}
}
