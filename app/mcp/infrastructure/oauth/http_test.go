//go:build integration

package oauth

import (
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
)

func TestHTTPFlow(t *testing.T) {
	db, e := sql.Open("postgres", os.Getenv("MCP_TEST_DSN"))
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	s := Store{db, []byte(strings.Repeat("b", 32)), "https://ql.example/mcp"}
	if e = s.Migrate(); e != nil {
		t.Fatal(e)
	}
	h := s.Handler()
	post := func(path, body, content string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("POST", path, strings.NewReader(body))
		r.Header.Set("Content-Type", content)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	const callback = "http://127.0.0.1:7777/callback"
	w := post("/oauth/register", `{"redirect_uris":["`+callback+`"],"token_endpoint_auth_method":"none"}`, "application/json")
	if w.Code != 201 {
		t.Fatalf("registration %d", w.Code)
	}
	var reg struct {
		Client string `json:"client_id"`
	}
	if e = json.Unmarshal(w.Body.Bytes(), &reg); e != nil || reg.Client == "" {
		t.Fatal(e)
	}
	verifier := strings.Repeat("X", 48)
	q := url.Values{"response_type": {"code"}, "client_id": {reg.Client}, "redirect_uri": {callback}, "scope": {"research:guide"}, "state": {"test"}, "resource": {s.Resource}, "code_challenge_method": {"S256"}, "code_challenge": {base64.RawURLEncoding.EncodeToString(digest(verifier))}}
	w = httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "/oauth/authorize?"+q.Encode(), nil))
	if w.Code != 302 {
		t.Fatalf("auth %d", w.Code)
	}
	id := strings.TrimPrefix(w.Header().Get("Location"), "/mcp/authorize/")
	if _, e = s.Bind(id, 42); e != nil {
		t.Fatal(e)
	}
	redir, e := s.Decide(id, 42, Decision{Approve: true, Minutes: 30, Scopes: []string{"research:guide"}})
	if e != nil {
		t.Fatal(e)
	}
	u, _ := url.Parse(redir)
	form := url.Values{"grant_type": {"authorization_code"}, "client_id": {reg.Client}, "redirect_uri": {callback}, "code": {u.Query().Get("code")}, "code_verifier": {verifier}, "resource": {s.Resource}}
	w = post("/oauth/token", form.Encode(), "application/x-www-form-urlencoded")
	var data map[string]any
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &data) != nil || data["access_token"] == nil || data["scope"] != "research:guide" {
		t.Fatal("exchange failed", w.Code)
	}
}

func TestQuotaAuditSchema(t *testing.T) {
	db, e := sql.Open("postgres", os.Getenv("MCP_TEST_DSN"))
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	if e = (Store{DB: db}).Migrate(); e != nil {
		t.Fatal(e)
	}
	var ok bool
	if e = db.QueryRow("select to_regclass('mcp.quota_audit') is not null").Scan(&ok); e != nil || !ok {
		t.Fatal("missing quota audit table", e)
	}
}

func TestQuotaEdit(t *testing.T) {
	db, e := sql.Open("postgres", os.Getenv("MCP_TEST_DSN"))
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	ctx := t.Context()
	s := Store{DB: db}
	if e = s.Migrate(); e != nil {
		t.Fatal(e)
	}
	current, e := s.AccountQuota(ctx, 7, 48561, nil)
	if e != nil || current.Limit != 20 {
		t.Fatal(current, e)
	}
	ch := make(chan error, 2)
	for range 2 {
		go func() {
			_, err := s.AccountQuota(ctx, 7, 48561, &QuotaEdit{Version: current.Version, Reason: "pause"})
			ch <- err
		}()
	}
	a, b := <-ch, <-ch
	if a != nil {
		a, b = b, a
	}
	if a != nil || b != Conflict {
		t.Fatal(a, b)
	}
	paused, e := s.AccountQuota(ctx, 7, 48561, nil)
	if e != nil || paused.Limit != 0 || paused.Source != "custom" {
		t.Fatal(paused, e)
	}
	restored, e := s.AccountQuota(ctx, 7, 48561, &QuotaEdit{Version: paused.Version, Reset: true, Reason: "restore"})
	if e != nil || restored.Source != "default" || restored.Remaining != 20 || restored.Version != current.Version+2 {
		t.Fatal(restored, e)
	}
	if _, err := s.AccountQuota(ctx, 7, 48561, &QuotaEdit{Version: restored.Version, Limit: 5, Reason: "invalid\x00reason"}); err == nil {
		t.Fatal("expected audit error")
	}
	if q, e := s.AccountQuota(ctx, 7, 48561, nil); e != nil || q != restored {
		t.Fatal("quota must roll back", q, e)
	}
}
