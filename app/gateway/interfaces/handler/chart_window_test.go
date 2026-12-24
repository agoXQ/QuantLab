package handler

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/agoXQ/QuantLab/app/gateway/internal/svc"
	"github.com/agoXQ/QuantLab/app/market/pb"
	"github.com/gin-gonic/gin"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

// Use the repository's loopback TestBreadthFixtureRPC server with the
// dedicated chart_window.sql fixture, never a live data source.
func TestChartWindowHTTP(t *testing.T) {
	if os.Getenv("CHART_WINDOW_HTTP") != "1" {
		t.Skip("requires local fixture RPC")
	}
	conn, err := grpc.NewClient("127.0.0.1:5191", grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	r := gin.New()
	NewHandler(&svc.ServiceContext{MarketDashboard: pb.NewMarketDashboardServiceClient(conn)}).registerMarketDashboards(r.Group("/markets"))
	for _, symbol := range []string{"688017", "000001", "920001"} {
		for _, group := range []string{"chips", "valuation", "flow", "margin", "chips,valuation,flow,margin"} {
			for i := 0; i < 2; i++ {
				ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
				req := httptest.NewRequestWithContext(ctx, "GET", "/markets/quotes/"+symbol+"/chart-context?source=daoshare&start=2025-12-29&end=2026-12-24&groups="+group, nil)
				w := httptest.NewRecorder()
				start := time.Now()
				r.ServeHTTP(w, req)
				elapsed := time.Since(start)
				cancel()
				var result struct {
					Data struct {
						Rows []struct{ Values map[string]float64 }
					}
				}
				if w.Code != 200 || elapsed >= 2*time.Second || json.Unmarshal(w.Body.Bytes(), &result) != nil || len(result.Data.Rows) != 240 {
					t.Fatalf("%s %s status=%d time=%s rows=%d", symbol, group, w.Code, elapsed, len(result.Data.Rows))
				}
				t.Log(symbol, group, i, elapsed)
				for _, row := range result.Data.Rows {
					for key, value := range map[string]float64{"winner": 42, "margin": 30, "pb": 2, "lg": 4, "sector_rate": 8} {
						owner := map[string]string{"winner": "chips", "margin": "margin", "pb": "valuation", "lg": "flow", "sector_rate": "flow"}[key]
						actual, ok := row.Values[key]
						if ok != (group == owner || group == "chips,valuation,flow,margin") || ok && actual != value {
							t.Fatalf("%s %s=%v", group, key, row.Values)
						}
					}
				}
			}
		}
	}
}
