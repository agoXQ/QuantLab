// Package testfixture wires an isolated PostgreSQL schema and the real Community RPC server for integration tests.
package testfixture

import (
	"database/sql"
	"fmt"
	"net/url"
	"os"
	"testing"
	"time"

	community "github.com/agoXQ/QuantLab/app/community/application/community"
	"github.com/agoXQ/QuantLab/app/community/infrastructure/repository/postgres"
	"github.com/agoXQ/QuantLab/app/community/internal/server"
	"github.com/agoXQ/QuantLab/app/community/internal/svc"
	"github.com/agoXQ/QuantLab/app/community/pb"
	"github.com/lib/pq"
)

func NewServer(service community.Service) pb.CommunityServiceServer {
	return server.NewCommunityServiceServer(&svc.ServiceContext{CommunitySvc: service})
}

func ReactionDB(t *testing.T) *sql.DB {
	t.Helper()
	dsn := os.Getenv("COMMUNITY_TEST_DSN")
	if dsn == "" {
		t.Skip("set COMMUNITY_TEST_DSN for isolated PostgreSQL tests")
	}
	u, err := url.Parse(dsn)
	if err != nil || u.Path != "/community_test" {
		t.Fatal("use a dedicated community_test database URL")
	}
	admin, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { admin.Close() })
	schema := fmt.Sprintf("g5_%d", time.Now().UnixNano())
	if _, err = admin.Exec("CREATE SCHEMA " + pq.QuoteIdentifier(schema)); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := admin.Exec("DROP SCHEMA " + pq.QuoteIdentifier(schema) + " CASCADE"); err != nil {
			t.Error(err)
		}
	})
	query := u.Query()
	query.Set("search_path", schema)
	u.RawQuery = query.Encode()
	db, err := sql.Open("postgres", u.String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	if err := postgres.EnsureSchema(t.Context(), db); err != nil {
		t.Fatal(err)
	}
	return db
}
