package server

import (
	"context"
	"database/sql"
	"github.com/agoXQ/QuantLab/app/market/infrastructure/postgres/breadth"
	"github.com/agoXQ/QuantLab/app/market/pb"
	_ "github.com/lib/pq"
	"google.golang.org/grpc"
	"net"
	"os"
	"testing"
	"time"
)

func TestBreadthFixtureRPC(t *testing.T) {
	if os.Getenv("BREADTH_E2E") != "1" {
		t.Skip("opt-in loopback fixture")
	}
	db, e := sql.Open("postgres", os.Getenv("BREADTH_TEST_DSN"))
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	var name string
	if e = db.QueryRow("select current_database()").Scan(&name); e != nil || name != "breadth_test" {
		t.Fatal("isolated database required", e)
	}
	if os.Getenv("BREADTH_V3") == "1" {
		var candidate string
		if e = db.QueryRow("select version from breadth.candidate where previous='' and as_of='2025-01-04' order by created_at desc limit 1").Scan(&candidate); e != nil {
			t.Fatal(e)
		}
		ctx := context.Background()
		if e = breadth.Switch(ctx, db, candidate, "", false); e != nil {
			t.Fatal(e)
		}
		defer func() {
			if e := breadth.Switch(ctx, db, candidate, "", true); e != nil {
				t.Error(e)
			}
		}()
	}
	l, e := net.Listen("tcp", "127.0.0.1:5191")
	if e != nil {
		t.Fatal(e)
	}
	s := grpc.NewServer()
	pb.RegisterMarketDashboardServiceServer(s, NewDashboardServer(db))
	time.AfterFunc(50*time.Second, s.Stop)
	if e = s.Serve(l); e != nil {
		t.Fatal(e)
	}
}
