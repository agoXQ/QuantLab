//go:build integration

package transport

import (
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"github.com/agoXQ/QuantLab/app/mcp/infrastructure/oauth"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
)

func TestAuthorizedHTTPDiscovery(t *testing.T) {
	db, err := sql.Open("postgres", os.Getenv("MCP_TEST_DSN"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	const cb = "https://host.example/result"
	const base = "https://ql.example"
	store := oauth.Store{DB: db, Resource: base + "/mcp", Secret: []byte(strings.Repeat("a", 32))}
	if err = store.Migrate(); err != nil {
		t.Fatal(err)
	}
	if err = store.Register("discovery", cb); err != nil {
		t.Fatal(err)
	}
	v := strings.Repeat("a", 45)
	hash := sha256.Sum256([]byte(v))
	scopes := []string{"research:guide"}
	id, err := store.Begin(oauth.Login{Client: "discovery", Callback: cb, State: "state", Resource: store.Resource, Scopes: scopes, Challenge: base64.RawURLEncoding.EncodeToString(hash[:])})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = store.Bind(id, 42); err != nil {
		t.Fatal(err)
	}
	redir, err := store.Decide(id, 42, oauth.Decision{Approve: true, Scopes: scopes, Minutes: 15})
	if err != nil {
		t.Fatal(err)
	}
	parsed, _ := url.Parse(redir)
	pair, err := store.Exchange("discovery", cb, store.Resource, parsed.Query().Get("code"), v)
	if err != nil {
		t.Fatal(err)
	}
	handler := Handler(Config{Enabled: true, Origin: base, Issuer: base, Resource: store.Resource, Auth: AccountAuth(store, accounts{owner: 42, status: 1})}, nil)
	call := func() *httptest.ResponseRecorder {
		r := httptest.NewRequest("POST", "/mcp", strings.NewReader(`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"capabilities","arguments":{}}}`))
		r.Header.Set("Mcp-Protocol-Version", "2025-11-25")
		r.Header.Set("Authorization", "Bearer "+pair.Access)
		r.Header.Set("Accept", "application/json, text/event-stream")
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		return w
	}
	if w := call(); w.Code != 200 || !strings.Contains(w.Body.String(), "***42") {
		t.Fatal(w.Code, w.Body.String())
	}
	records, _, err := store.History(t.Context(), 42, "capabilities", "", 1)
	if err != nil || len(records) != 1 || records[0].Outcome != "ok" || records[0].Request == "" {
		t.Fatal("missing audit", records, err)
	}
	if _, err = db.Exec("UPDATE mcp.grants SET revoked_at=now() WHERE client_id='discovery'"); err != nil {
		t.Fatal(err)
	}
	if w := call(); w.Code != 401 {
		t.Fatal("revoked", w.Code)
	}
}

func TestAuditSchema(t *testing.T) {
	db, err := sql.Open("postgres", os.Getenv("MCP_TEST_DSN"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err = (oauth.Store{DB: db}).Migrate(); err != nil {
		t.Fatal(err)
	}
	var cols int
	if err = db.QueryRow("SELECT count(*) FROM information_schema.columns WHERE table_schema='mcp' AND table_name='audit_events' AND column_name IN ('request_id','owner_id','action','outcome','client_id','usage_delta')").Scan(&cols); err != nil {
		t.Fatal(err)
	}
	if cols != 6 {
		t.Fatalf("audit columns=%d, want 6", cols)
	}
}
