package handler

import (
	"net/http/httptest"
	"net/netip"
	"os"
	"os/exec"
	"sync/atomic"
	"testing"

	"github.com/agoXQ/QuantLab/app/gateway/internal/svc"
	"github.com/agoXQ/QuantLab/app/market/pb"
	"github.com/gin-gonic/gin"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

func TestFundRankingsBrowser(t *testing.T) {
	dir, rpc := os.Getenv("FUND_RANKINGS_FE"), os.Getenv("FUND_RANKINGS_RPC")
	if dir == "" || rpc == "" {
		t.Skip("set FUND_RANKINGS_FE and FUND_RANKINGS_RPC for browser integration")
	}
	addr, err := netip.ParseAddrPort(rpc)
	if err != nil || !addr.Addr().IsLoopback() || addr.Port() == 0 {
		t.Fatal("FUND_RANKINGS_RPC must be a loopback IP and port")
	}
	conn, err := grpc.NewClient(rpc, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()

	// Node can exit successfully when no tests match the name pattern.
	var pageTwo atomic.Bool
	router := gin.New()
	router.Use(func(c *gin.Context) {
		c.Next()
		if c.FullPath() == "/api/v1/markets/funds/rankings" && c.Query("page") == "2" && c.Writer.Status() == 200 {
			pageTwo.Store(true)
		}
	})
	handler := NewHandler(&svc.ServiceContext{MarketDashboard: pb.NewMarketDashboardServiceClient(conn)})
	handler.registerMarketDashboards(router.Group("/api/v1/markets"))
	server := httptest.NewServer(router)
	defer server.Close()

	cmd := exec.CommandContext(t.Context(), "node", "--test", "--test-name-pattern=database", "scripts/fund-rankings.browser.mjs")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "FUND_RANKINGS_ORIGIN="+server.URL)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		t.Fatal(err)
	}
	if !pageTwo.Load() {
		t.Fatal("browser did not fetch the second page through the gateway")
	}
}
