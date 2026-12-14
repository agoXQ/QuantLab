//go:build studio_integration

package tests

import (
	"github.com/agoXQ/QuantLab/app/backtest/domain/security"
	"github.com/agoXQ/QuantLab/app/backtest/infrastructure/repository/memory"
	syncs "github.com/agoXQ/QuantLab/app/backtest/infrastructure/strategysync"
	"github.com/agoXQ/QuantLab/app/backtest/internal/server"
	"github.com/agoXQ/QuantLab/app/backtest/internal/svc"
	"github.com/agoXQ/QuantLab/app/backtest/pb"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"net"
	"os"
	"testing"
	"time"
)

type studioClient struct{ c *grpc.ClientConn }

func (s studioClient) Conn() *grpc.ClientConn { return s.c }

// TestStudioBridge serves synthetic data only on loopback during the browser suite.
func TestStudioBridge(t *testing.T) {
	dir := os.Getenv("STUDIO_FIXTURE_DIR")
	if dir == "" {
		t.Fatal("set STUDIO_FIXTURE_DIR to an empty temporary directory")
	}

	conn, err := grpc.NewClient("127.0.0.1:15982", grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	f := newFixture(t)
	f.deps.Securities = security.StaticSource{Codes: []string{"000001"}}
	f.deps.Explains = memory.NewExplainRepository()
	dates := daily(time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC), 22)
	bars := linearBars(dates, 10, .02)
	for i := range bars {
		bars[i].Open = 10
	}
	f.provider.SetCalendar(dates)
	f.provider.SetBars("000001", bars)
	f.formula.SetBars("000001", formulaBars(bars))
	f.enableAsync(t, 1)
	g := grpc.NewServer()
	pb.RegisterBacktestServiceServer(g, server.NewBacktestServiceServer(&svc.ServiceContext{BacktestSvc: f.svc, StrategyResolver: syncs.NewGRPCResolver(studioClient{conn})}))
	l, err := net.Listen("tcp", "127.0.0.1:15981")
	if err != nil {
		t.Fatal(err)
	}
	go g.Serve(l)
	defer g.Stop()
	for i := 0; i < 600; i++ {
		if _, e := os.Stat(dir + "/done"); e == nil {
			return
		}
		time.Sleep(time.Second)
	}
	t.Fatal("browser did not signal completion")
}
