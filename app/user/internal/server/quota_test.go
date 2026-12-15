//go:build integration

package server

import (
	"context"
	"database/sql"
	"github.com/agoXQ/QuantLab/app/user/internal/svc"
	"github.com/agoXQ/QuantLab/app/user/pb"
	_ "github.com/lib/pq"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"os"
	"testing"
)

func TestQuotaTargetEmail(t *testing.T) {
	if os.Getenv("MCP_TEST_DSN") == "" {
		t.Skip("use disposable MCP test database")
	}
	db, e := sql.Open("postgres", os.Getenv("MCP_TEST_DSN"))
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	if _, e = db.Exec("CREATE TEMP TABLE app_user(id bigint,email text,status int); INSERT INTO app_user VALUES(8,'admin@example.com',1),(9,'Mixed@Example.com',1)"); e != nil {
		t.Fatal(e)
	}
	t.Setenv("MCP_QUOTA_ADMIN_ID", "8")
	s := NewUserServiceServer(&svc.ServiceContext{DB: db})
	call := func(ctx context.Context, email string, want codes.Code) {
		r, e := s.ResolveQuotaTarget(ctx, &pb.QuotaEmail{Email: email})
		if status.Code(e) != want || want == codes.OK && r.Id != 9 {
			t.Fatal(r, e)
		}
	}
	call(t.Context(), "mixed@example.com", codes.PermissionDenied)
	ctx := metadata.NewIncomingContext(t.Context(), metadata.Pairs("x-user-id", "8"))
	call(ctx, " Mixed@example.COM ", codes.OK)
	call(ctx, "%@example.com", codes.NotFound)
	if _, e = db.Exec("UPDATE app_user SET status=2 WHERE id=8"); e != nil {
		t.Fatal(e)
	}
	call(ctx, "mixed@example.com", codes.NotFound)
}
