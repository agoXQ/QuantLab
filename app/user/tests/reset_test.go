package tests

import (
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	pg "github.com/agoXQ/QuantLab/app/user/infrastructure/repository/postgres"
	"github.com/agoXQ/QuantLab/app/user/infrastructure/token"
	"os"
	"strings"
	"testing"
)

func TestResetMigration(t *testing.T) {
	d := os.Getenv("USER_TEST_DSN")
	if d == "" {
		t.Skip("isolated PostgreSQL required")
	}
	db, e := sql.Open("postgres", d)
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	ctx := context.Background()
	for range 2 {
		if e = pg.EnsureSchema(ctx, db); e != nil {
			t.Fatal(e)
		}
	}
	tx, e := db.Begin()
	if e != nil {
		t.Fatal(e)
	}
	defer tx.Rollback()
	var n int
	if e = tx.QueryRow("select count(*) from information_schema.columns where table_name='app_user' and column_name in ('session_version','eligibility_version')").Scan(&n); e != nil || n != 2 {
		t.Fatalf("expected two account versions, got %d %v", n, e)
	}
	if _, e = tx.Exec("insert into app_user(id,username,email,password_hash) values(98765,'migration','m@example.org','old');update app_user set status=2 where id=98765;update app_user set status=1 where id=98765"); e != nil {
		t.Fatal(e)
	}
	if e = tx.QueryRow("select eligibility_version from app_user where id=98765 and session_version=0").Scan(&n); e != nil || n != 2 {
		t.Fatal(n, e)
	}
}
func TestStaleProfile(t *testing.T) {
	d := os.Getenv("USER_TEST_DSN")
	if d == "" {
		t.Skip("isolated PostgreSQL required")
	}
	db, e := sql.Open("postgres", d)
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	ctx := context.Background()
	if e = pg.EnsureSchema(ctx, db); e != nil {
		t.Fatal(e)
	}
	var id int64
	if e = db.QueryRow("insert into app_user(username,email,password_hash) values('staleprofile','stale@example.org','old') returning id").Scan(&id); e != nil {
		t.Fatal(e)
	}
	defer db.Exec("delete from app_user where id=$1", id)
	repo := pg.NewUserRepository(db)
	u, e := repo.Get(ctx, id)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = db.Exec("update app_user set password_hash='changed' where id=$1", id); e != nil {
		t.Fatal(e)
	}
	u.Bio = "bio"
	if e = repo.Update(ctx, u); e != nil {
		t.Fatal(e)
	}
	now, e := repo.Get(ctx, id)
	if e != nil || now.PasswordHash != "changed" || now.Bio != "bio" {
		t.Fatal("stale profile restored old password")
	}
}
func TestPairVersions(t *testing.T) {
	jwt := token.MustNewJWTIssuer(token.Config{Secret: strings.Repeat("a", 48)})
	pair, e := jwt.Issue(42)
	if e != nil {
		t.Fatal(e)
	}
	for _, raw := range []string{pair.AccessToken, pair.RefreshToken} {
		b, _ := base64.RawURLEncoding.DecodeString(strings.Split(raw, ".")[1])
		var body map[string]any
		json.Unmarshal(b, &body)
		if body["sv"] != float64(0) {
			t.Error("missing session version")
		}
	}
}
