package handler

import (
	"github.com/agoXQ/QuantLab/app/gateway/internal/svc"
	"github.com/agoXQ/QuantLab/app/market/pb"
	"github.com/gin-gonic/gin"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"net/http/httptest"
	"os"
	"os/exec"
	"testing"
)

func TestBreadthBrowser(t *testing.T) {
	dir := os.Getenv("BREADTH_FE")
	if dir == "" {
		t.Skip("opt-in browser integration")
	}
	c, e := grpc.NewClient("127.0.0.1:5191", grpc.WithTransportCredentials(insecure.NewCredentials()))
	if e != nil {
		t.Fatal(e)
	}
	defer c.Close()
	r := gin.New()
	NewHandler(&svc.ServiceContext{MarketDashboard: pb.NewMarketDashboardServiceClient(c)}).registerMarketDashboards(r.Group("/api/v1/markets"))
	h := httptest.NewServer(r)
	defer h.Close()
	cmd := exec.Command("node", "--test", "--test-name-pattern=database", "scripts/breadth.browser.mjs")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "BREADTH_ORIGIN="+h.URL, "VITE_MARKET_BREADTH=true")
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if e = cmd.Run(); e != nil {
		t.Fatal(e)
	}
}
