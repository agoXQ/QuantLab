// Package marketfixture exposes the real Market gRPC stack to Gateway tests.
// Only the transport and the connection-local security table are test fixtures.
package marketfixture

import (
	"context"
	"database/sql"
	_ "embed"
	"net"
	"os"
	"testing"

	_ "github.com/lib/pq"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/test/bufconn"

	"github.com/agoXQ/QuantLab/app/market/application/market"
	"github.com/agoXQ/QuantLab/app/market/infrastructure/postgres"
	"github.com/agoXQ/QuantLab/app/market/internal/server"
	"github.com/agoXQ/QuantLab/app/market/internal/svc"
	"github.com/agoXQ/QuantLab/app/market/pb"
)

//go:embed sidebar.sql
var sidebarSQL string

func SidebarClient(t *testing.T) pb.MarketDataServiceClient {
	t.Helper()
	dsn := os.Getenv("SIDEBAR_TEST_DSN")
	if dsn == "" {
		t.Skip("set SIDEBAR_TEST_DSN for temporary table")
	}
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	db.SetMaxOpenConns(1)
	if _, err := db.ExecContext(t.Context(), sidebarSQL); err != nil {
		t.Fatal(err)
	}

	service := market.NewService(market.Dependencies{Securities: postgres.NewSecurityRepository(db)})
	rpc := grpc.NewServer()
	pb.RegisterMarketDataServiceServer(rpc, server.NewMarketDataServiceServer(&svc.ServiceContext{MarketService: service}))
	listener := bufconn.Listen(1 << 20)
	t.Cleanup(rpc.Stop)
	go rpc.Serve(listener)
	conn, err := grpc.NewClient("passthrough:///market", grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return listener.DialContext(ctx) }))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	return pb.NewMarketDataServiceClient(conn)
}
