//go:build integration

package oauth

import (
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	_ "github.com/lib/pq"
	"net/url"
	"os"
	"strings"
	"testing"
)

func TestLifecycle(t *testing.T) {
	db, e := sql.Open("postgres", os.Getenv("MCP_TEST_DSN"))
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	if e = db.Ping(); e != nil {
		t.Fatal(e)
	}
	s := Store{db, []byte(strings.Repeat("a", 32)), "https://ql.example/mcp"}
	if e = s.Migrate(); e != nil {
		t.Fatal(e)
	}
	const client = "codex"
	const cb = "http://127.0.0.1:8111/callback"
	if e = s.Register(client, cb); e != nil {
		t.Fatal(e)
	}
	verifier := strings.Repeat("x", 50)
	sum := sha256.Sum256([]byte(verifier))
	cc := base64.RawURLEncoding.EncodeToString(sum[:])
	if _, e = s.Issue(client, cb+"/other", cc, 42); e == nil {
		t.Error("unregistered callback accepted")
	}
	code, e := s.Issue(client, cb, cc, 42)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.Exchange(client, cb, "wrong", code, verifier); e == nil {
		t.Fatal("bad audience")
	}
	if _, e = s.Exchange(client, cb, s.Resource, code, strings.Repeat("b", 50)); e == nil {
		t.Fatal("bad verifier")
	}
	p, e := s.Exchange(client, cb, s.Resource, code, verifier)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.Exchange(client, cb, s.Resource, code, verifier); e == nil {
		t.Fatal("reused code")
	}
	if id, e := s.Owner(p.Access); e != nil || id != 42 {
		t.Fatal(id, e)
	}
	next, e := s.Refresh(client, s.Resource, p.Refresh)
	if e != nil || next.Refresh == p.Refresh {
		t.Fatal(e)
	}
	if _, e = s.Refresh(client, s.Resource, p.Refresh); e == nil {
		t.Fatal("replayed refresh")
	}
	if _, e = s.Owner(next.Access); e == nil {
		t.Fatal("family still active")
	}
}
func TestExpiryAndLogin(t *testing.T) {
	db, e := sql.Open("postgres", os.Getenv("MCP_TEST_DSN"))
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	s := Store{db, []byte(strings.Repeat("b", 32)), "https://ql.example/mcp"}
	if e = s.Migrate(); e != nil {
		t.Fatal(e)
	}
	const client = "cli"
	const cb = "http://127.0.0.1:7111/callback"
	if e = s.Register(client, cb); e != nil {
		t.Fatal(e)
	}
	v := strings.Repeat("y", 50)
	cc := base64.RawURLEncoding.EncodeToString(digest(v))
	code, e := s.Issue(client, cb, cc, 42)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = db.Exec("UPDATE mcp.codes SET expires_at=now() WHERE digest=$1", digest(code)); e != nil {
		t.Fatal(e)
	}
	if _, e = s.Exchange(client, cb, s.Resource, code, v); e == nil {
		t.Fatal("expired code")
	}
	var ready bool
	if e = db.QueryRow("SELECT to_regclass('mcp.oauth_transactions') IS NOT NULL").Scan(&ready); e != nil {
		t.Fatal(e)
	}
	if !ready {
		t.Fatal("missing login transaction storage")
	}
}

// Issue exercises the full login rather than minting fixtures directly.
func (s Store) Issue(client, callback, challenge string, owner int64) (string, error) {
	scopes := []string{"research:guide"}
	id, e := s.Begin(Login{client, callback, challenge, "state", s.Resource, scopes})
	if e != nil {
		return "", e
	}
	if _, e = s.Bind(id, owner); e != nil {
		return "", e
	}
	if _, e = s.Bind(id, owner+1); e == nil {
		return "", invalid
	}
	d := Decision{Approve: true, Minutes: 60, Scopes: scopes}
	raw, e := s.Decide(id, owner, d)
	if e != nil {
		return "", e
	}
	if _, e = s.Decide(id, owner, d); e == nil {
		return "", invalid
	}
	u, e := url.Parse(raw)
	if e != nil {
		return "", e
	}
	return u.Query().Get("code"), nil
}
