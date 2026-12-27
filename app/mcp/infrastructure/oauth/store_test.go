//go:build integration

package oauth

import (
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"fmt"
	_ "github.com/lib/pq"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"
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
	refresh := func(id string, resource ...string) *httptest.ResponseRecorder {
		vals := url.Values{"grant_type": {"refresh_token"}, "client_id": {id}, "refresh_token": {p.Refresh}}
		if resource != nil {
			vals["resource"] = resource
		}
		req := httptest.NewRequest("POST", "/oauth/token", strings.NewReader(vals.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		w := httptest.NewRecorder()
		s.exchangeHTTP(w, req)
		return w
	}
	for _, bad := range []*httptest.ResponseRecorder{refresh("other"), refresh(client, ""), refresh(client, "wrong"), refresh(client, s.Resource, s.Resource)} {
		if bad.Code != 400 {
			t.Fatal("accepted invalid refresh", bad.Code)
		}
	}
	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if _, err = tx.Exec("SELECT digest FROM mcp.tokens WHERE digest=$1 FOR UPDATE", digest(p.Refresh)); err != nil {
		t.Fatal(err)
	}
	result := make(chan *httptest.ResponseRecorder, 1)
	go func() { result <- refresh(client) }()
	select {
	case blocked := <-result:
		if blocked.Code != 503 || blocked.Header().Get("Retry-After") == "" || strings.Contains(blocked.Body.String(), "access_token") {
			t.Fatal("bad busy response", blocked.Code)
		}
	case <-time.After(time.Second):
		t.Fatal("concurrent refresh waits on used token")
	}
	if err = tx.Rollback(); err != nil {
		t.Fatal(err)
	}
	w := refresh(client)
	if w.Code != 200 {
		t.Fatal("single-resource refresh without resource", w.Code)
	}
	var tokens map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &tokens); err != nil {
		t.Fatal(err)
	}
	if tokens["refresh_token"] == p.Refresh {
		t.Fatal("missing rotation")
	}
	p.Refresh = tokens["refresh_token"].(string)
	next, e := s.Refresh(client, s.Resource, p.Refresh)
	if e != nil || next.Refresh == p.Refresh {
		t.Fatal(e)
	}
	// Replay after the near-simultaneous conflict interval.
	if _, err := db.Exec("UPDATE mcp.tokens SET used_at=clock_timestamp()-interval '1 second' WHERE digest=$1", digest(p.Refresh)); err != nil {
		t.Fatal(err)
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
	code, e = s.Issue(client, cb, cc, 42)
	if e != nil {
		t.Fatal(e)
	}
	pair, e := s.Exchange(client, cb, s.Resource, code, v)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = db.Exec("UPDATE mcp.tokens SET expires_at=now() WHERE digest=$1", digest(pair.Refresh)); e != nil {
		t.Fatal(e)
	}
	if _, e = s.Refresh(client, s.Resource, pair.Refresh); e == nil {
		t.Fatal("expired refresh accepted")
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
func TestAuditIsolation(t *testing.T) {
	db, e := sql.Open("postgres", os.Getenv("MCP_TEST_DSN"))
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	s := Store{db, []byte(strings.Repeat("a", 32)), "https://ql.example/mcp"}
	if e = s.Migrate(); e != nil {
		t.Fatal(e)
	}
	ctx := t.Context()
	for i, owner := range []int64{91, 92, 91, 91} {
		id := fmt.Sprintf("00000000-0000-0000-0000-%012d", i)
		ok, e := s.Start(ctx, Principal{Owner: owner, Client: "c"}, id, "capabilities", 2)
		if e != nil || ok != (i < 3) {
			t.Fatal(ok, e)
		}
		if ok {
			if e = s.Finish(ctx, id, "ok"); e != nil {
				t.Fatal(e)
			}
		}
	}
	first, c, e := s.History(ctx, 91, "", "", 2)
	if e != nil || len(first) != 2 || first[0].Outcome != "RATE_LIMITED" || c == "" {
		t.Fatal(first, e)
	}
	for _, v := range []struct {
		o    int64
		f, c string
	}{{92, "", c}, {91, "x", c}, {91, "", c + "1"}} {
		if _, _, e = s.History(ctx, v.o, v.f, v.c, 2); e == nil {
			t.Fatal("cursor reuse")
		}
	}
	second, next, e := s.History(ctx, 91, "", c, 2)
	if e != nil || len(second) != 1 || next != "" || second[0].Request == first[1].Request {
		t.Fatal(second, e)
	}
}
func TestAuditWriteRollback(t *testing.T) {
	db, e := sql.Open("postgres", os.Getenv("MCP_TEST_DSN"))
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	s := Store{db, []byte(strings.Repeat("a", 32)), "https://ql.example/mcp"}
	if e = s.Migrate(); e != nil {
		t.Fatal(e)
	}
	if e = s.Register("rollback", "https://test.example/"); e != nil {
		t.Fatal(e)
	}
	tx, e := db.Begin()
	if e != nil {
		t.Fatal(e)
	}
	defer tx.Rollback()
	if _, e = tx.Exec("ALTER TABLE mcp.audit_events ADD CONSTRAINT block_test CHECK(owner_id<>999)"); e != nil {
		t.Fatal(e)
	}
	if _, e = tx.Exec(`INSERT INTO mcp.grants(id,owner_id,client_id,resource,scopes,expires_at) VALUES(gen_random_uuid(),999,'rollback','r','{}',now())`); e == nil || !strings.Contains(e.Error(), "block_test") {
		t.Fatal("audit constraint did not abort grant creation", e)
	}
	if tx.Commit() == nil {
		t.Fatal("grant committed")
	}
	var n int
	if e = db.QueryRow("SELECT count(*) FROM mcp.grants WHERE owner_id=999").Scan(&n); e != nil || n != 0 {
		t.Fatal(n, e)
	}
}
