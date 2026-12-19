package server

import (
	"database/sql"
	"github.com/agoXQ/QuantLab/app/backtest/internal/svc"
	"github.com/agoXQ/QuantLab/app/backtest/pb"
	"github.com/agoXQ/QuantLab/pkg/privatecommand"
	_ "github.com/lib/pq"
	"google.golang.org/grpc/metadata"
	"os"
	"testing"
)

func TestFreshGrant(t *testing.T) {
	if os.Getenv("QL_TEST_PG") == "" {
		t.Skip("requires isolated pg")
	}
	db, e := sql.Open("postgres", os.Getenv("QL_TEST_PG"))
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	run := func(q string) {
		if _, e := db.Exec(q); e != nil {
			t.Fatal(e)
		}
	}
	run("CREATE TEMP TABLE backtest_evidence_access(owner_id bigint,kinds text[],expires_at timestamptz); INSERT INTO backtest_evidence_access VALUES (1,'{orders}',now()+interval '1 hour'),(2,'{trades}',now()+interval '1 hour')")
	s := NewBacktestServiceServer(&svc.ServiceContext{DB: db})
	t.Setenv("MCP_BACKTEST_SECRET", "01234567890123456789012345678901")
	q := &pb.EvidencePermissionsRequest{}
	md, _ := metadata.FromOutgoingContext(privatecommand.Sign(t.Context(), 1, q))
	ctx := metadata.NewIncomingContext(t.Context(), md)
	if r, e := s.EvidencePermissions(ctx, q); e != nil || len(r.Kinds) != 1 || r.Kinds[0] != "orders" {
		t.Fatal(r, e)
	}
	run("UPDATE backtest_evidence_access SET expires_at=now() WHERE owner_id=1")
	if r, e := s.EvidencePermissions(ctx, q); e != nil || len(r.Kinds) != 0 {
		t.Fatal(r, e)
	}
	if _, e := s.EvidencePermissions(t.Context(), q); e == nil {
		t.Fatal("unsigned")
	}
}
