//go:build studio_integration

package tests

import (
	"github.com/agoXQ/QuantLab/app/strategy/internal/server"
	"github.com/agoXQ/QuantLab/app/strategy/internal/svc"
	"github.com/agoXQ/QuantLab/app/strategy/pb"
	"google.golang.org/grpc"
	"net"
	"os"
	"testing"
	"time"
)

// TestStudioBridge serves synthetic data only on loopback during the browser suite.
func TestStudioBridge(t *testing.T) {
	dir := os.Getenv("STUDIO_FIXTURE_DIR")
	if dir == "" {
		t.Fatal("set STUDIO_FIXTURE_DIR to an empty temporary directory")
	}

	f := newFixture(t)
	g := grpc.NewServer()
	pb.RegisterStrategyServiceServer(g, server.NewStrategyServiceServer(&svc.ServiceContext{StrategySvc: f.svc}))
	l, err := net.Listen("tcp", "127.0.0.1:15982")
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
