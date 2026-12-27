//go:build integration

package oauth

import (
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"net/http/httptest"
	"net/url"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

func renewalStore(t *testing.T) Store {
	t.Helper()
	db, err := sql.Open("postgres", os.Getenv("MCP_TEST_DSN"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	s := Store{DB: db, Secret: []byte(strings.Repeat("r", 32)), Resource: "https://ql.example/mcp"}
	if err := s.Migrate(); err != nil {
		t.Fatal(err)
	}
	return s
}

// Create a separate authorization through the regular consent and code flow.
func renewalGrant(t *testing.T, s Store) (Principal, Pair) {
	t.Helper()
	const callback = "http://127.0.0.1:7111/callback"
	client := uuid.NewString()
	if err := s.Register(client, callback); err != nil {
		t.Fatal(err)
	}
	verifier := strings.Repeat("r", 50)
	code, err := s.Issue(client, callback, base64.RawURLEncoding.EncodeToString(digest(verifier)), 42)
	if err != nil {
		t.Fatal(err)
	}
	pair, err := s.Exchange(client, callback, s.Resource, code, verifier)
	if err != nil {
		t.Fatal(err)
	}
	p, err := s.principal(t.Context(), pair.Access)
	if err != nil {
		t.Fatal(err)
	}
	return p, pair
}

func refreshHTTP(s Store, client, raw string) *httptest.ResponseRecorder {
	form := url.Values{"client_id": {client}, "grant_type": {"refresh_token"}, "refresh_token": {raw}}
	req := httptest.NewRequest("POST", "/oauth/token", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	s.exchangeHTTP(w, req)
	return w
}

func requireRefreshConflict(t *testing.T, w *httptest.ResponseRecorder) {
	t.Helper()
	var response map[string]any
	if w.Code != 503 || w.Header().Get("Retry-After") != "1" || json.Unmarshal(w.Body.Bytes(), &response) != nil ||
		len(response) != 1 || response["error"] != "temporarily_unavailable" {
		t.Fatalf("want 503 with retry hint and no credentials, got status %d", w.Code)
	}
}

func TestRefreshAfterCommit(t *testing.T) {
	first, second := renewalStore(t), renewalStore(t)
	p, initial := renewalGrant(t, first)
	var deadline time.Time
	if err := first.DB.QueryRow("SELECT expires_at FROM mcp.grants WHERE id=$1", p.Grant).Scan(&deadline); err != nil {
		t.Fatal(err)
	}
	useTime := func() time.Time {
		var used time.Time
		if err := first.DB.QueryRow("SELECT used_at FROM mcp.tokens WHERE digest=$1", digest(initial.Refresh)).Scan(&used); err != nil {
			t.Fatal(err)
		}
		return used
	}
	winner, err := first.Refresh(p.Client, first.Resource, initial.Refresh)
	if err != nil {
		t.Fatal(err)
	}
	used := useTime()
	if _, err := second.Refresh("different", second.Resource, initial.Refresh); err == nil || err == refreshBusy {
		t.Fatal("client mismatch classified as competition")
	}
	if _, err := second.Refresh(p.Client, "wrong", initial.Refresh); err == nil || err == refreshBusy {
		t.Fatal("resource mismatch classified as competition")
	}
	for range 2 {
		requireRefreshConflict(t, refreshHTTP(second, p.Client, initial.Refresh))
	}
	if !used.Equal(useTime()) {
		t.Fatal("duplicate extended the competition window")
	}
	var count int
	var latest time.Time
	if err := first.DB.QueryRow("SELECT count(*),max(expires_at) FROM mcp.tokens WHERE grant_id=$1", p.Grant).Scan(&count, &latest); err != nil {
		t.Fatal(err)
	}
	if count != 4 || !latest.Equal(deadline) {
		t.Fatal("unexpected issuance or changed expiry", count)
	}
	principal, err := second.principal(t.Context(), winner.Access)
	if err != nil || principal.Grant != p.Grant || principal.Owner != p.Owner || !slices.Equal(principal.Scopes, p.Scopes) {
		t.Fatal("winner lost its authorization", err)
	}
	if _, err = second.Refresh(p.Client, second.Resource, winner.Refresh); err != nil {
		t.Fatal("winner could not rotate again", err)
	}
}

func TestRefreshReplayProtection(t *testing.T) {
	s := renewalStore(t)
	_, independent := renewalGrant(t, s)
	for _, mode := range []string{"delayed", "older-generation", "tied-time", "clock-reversal"} {
		t.Run(mode, func(t *testing.T) {
			p, initial := renewalGrant(t, s)
			winner, err := s.Refresh(p.Client, s.Resource, initial.Refresh)
			if err != nil {
				t.Fatal(err)
			}
			edit := func(stmt string, args ...any) {
				t.Helper()
				if _, err := s.DB.Exec(stmt, args...); err != nil {
					t.Fatal(err)
				}
			}
			switch mode {
			case "delayed":
				// The adjacent request must be refused without prematurely revoking the winner.
				attempt := refreshHTTP(s, p.Client, initial.Refresh)
				if _, err := s.Owner(winner.Access); err != nil {
					t.Fatal("winner prematurely revoked", err)
				}
				requireRefreshConflict(t, attempt)
				edit("UPDATE mcp.tokens SET used_at=clock_timestamp()-interval '250 milliseconds' WHERE digest=$1", digest(initial.Refresh))
			case "older-generation", "tied-time":
				previous := winner.Refresh
				winner, err = s.Refresh(p.Client, s.Resource, previous)
				if err != nil {
					t.Fatal(err)
				}
				if mode == "tied-time" {
					edit("UPDATE mcp.tokens SET used_at=(SELECT used_at FROM mcp.tokens WHERE digest=$1) WHERE digest=$2", digest(previous), digest(initial.Refresh))
				}
			case "clock-reversal":
				edit("UPDATE mcp.tokens SET used_at=clock_timestamp()+interval '1 minute' WHERE digest=$1", digest(initial.Refresh))
			}
			if pair, err := s.Refresh(p.Client, s.Resource, initial.Refresh); err != invalid || pair != (Pair{}) {
				t.Fatal("expected invalid_grant with no credentials", err)
			}
			if _, err := s.Owner(winner.Access); err == nil {
				t.Fatal("replay left successor active")
			}
			if _, err := s.Refresh(p.Client, s.Resource, winner.Refresh); err != invalid {
				t.Fatal("revoked authorization refreshed", err)
			}
			if _, err := s.Owner(independent.Access); err != nil {
				t.Fatal("independent grant affected", err)
			}
			var revoked int
			if err := s.DB.QueryRow("SELECT count(*) FROM mcp.audit_events WHERE client_id=$1 AND action='grant.revoke'", p.Client).Scan(&revoked); err != nil || revoked != 1 {
				t.Fatal("revocation count", revoked, err)
			}
		})
	}
}

// Independent client pools should not both rotate or revoke the same family.
func TestRefreshConcurrentStores(t *testing.T) {
	first, second := renewalStore(t), renewalStore(t)
	p, initial := renewalGrant(t, first)
	start := make(chan struct{})
	results := make(chan *httptest.ResponseRecorder, 2)
	for _, s := range []Store{first, second} {
		go func() {
			<-start
			results <- refreshHTTP(s, p.Client, initial.Refresh)
		}()
	}
	close(start)
	winner, loser := <-results, <-results
	if winner.Code != 200 {
		winner, loser = loser, winner
	}
	requireRefreshConflict(t, loser)
	var pair struct {
		Access  string `json:"access_token"`
		Refresh string `json:"refresh_token"`
	}
	if winner.Code != 200 || json.Unmarshal(winner.Body.Bytes(), &pair) != nil || pair.Access == "" || pair.Refresh == "" {
		t.Fatal("expected exactly one successful rotation", winner.Code)
	}
	if _, err := first.Owner(pair.Access); err != nil {
		t.Fatal("concurrent rotation invalidated winner", err)
	}
}

func TestRefreshInactiveGrant(t *testing.T) {
	s := renewalStore(t)
	for _, change := range []string{"expires_at=clock_timestamp()", "revoked_at=clock_timestamp()"} {
		t.Run(change, func(t *testing.T) {
			p, initial := renewalGrant(t, s)
			winner, err := s.Refresh(p.Client, s.Resource, initial.Refresh)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := s.DB.Exec("UPDATE mcp.grants SET "+change+" WHERE id=$1", p.Grant); err != nil {
				t.Fatal(err)
			}
			for _, raw := range []string{initial.Refresh, winner.Refresh} {
				if pair, err := s.Refresh(p.Client, s.Resource, raw); err != invalid || pair != (Pair{}) {
					t.Fatal("inactive grant must never be retryable", err)
				}
			}
			if _, err := s.Owner(winner.Access); err == nil {
				t.Fatal("inactive grant accepted")
			}
		})
	}
}

// A plain row lock can delay a refresh past expiry without changing the row.
// PostgreSQL can evaluate a SELECT's target list before waiting for FOR UPDATE.
func TestRefreshGrantExpiresWhileWaitingForLock(t *testing.T) {
	s := renewalStore(t)
	p, initial := renewalGrant(t, s)
	blocker, err := s.DB.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer blocker.Rollback()
	// Warm the other connection before starting the short grant lifetime.
	if _, err := s.DB.Exec("UPDATE mcp.grants SET expires_at=clock_timestamp()+interval '250 milliseconds' WHERE id=$1", p.Grant); err != nil {
		t.Fatal(err)
	}
	if _, err := blocker.Exec("SELECT id FROM mcp.grants WHERE id=$1 FOR UPDATE", p.Grant); err != nil {
		t.Fatal(err)
	}
	result := make(chan *httptest.ResponseRecorder, 1)
	go func() { result <- refreshHTTP(s, p.Client, initial.Refresh) }()
	// Observe an actual lock wait before expiry, then release at the database deadline.
	var sawWait bool
	for {
		var waiting, expired bool
		err := blocker.QueryRow(`SELECT EXISTS (
 SELECT 1 FROM pg_stat_activity WHERE pg_backend_pid()=ANY(pg_blocking_pids(pid))
),clock_timestamp()>=expires_at FROM mcp.grants WHERE id=$1`, p.Grant).Scan(&waiting, &expired)
		if err != nil {
			t.Fatal(err)
		}
		if expired {
			break
		}
		sawWait = sawWait || waiting
		time.Sleep(5 * time.Millisecond)
	}
	if err := blocker.Rollback(); err != nil {
		t.Fatal(err)
	}
	w := <-result
	if !sawWait {
		t.Fatal("fixture did not observe a blocked refresh before expiry")
	}
	var count, used int
	if err := s.DB.QueryRow("SELECT count(*),count(used_at) FROM mcp.tokens WHERE grant_id=$1", p.Grant).Scan(&count, &used); err != nil {
		t.Fatal(err)
	}
	var response map[string]any
	if count != 2 || used != 0 || w.Code != 400 || json.Unmarshal(w.Body.Bytes(), &response) != nil || len(response) != 1 || response["error"] != "invalid_grant" {
		t.Fatalf("expected invalid_grant without rotation after lock wait, got HTTP %d with %d tokens and %d consumed", w.Code, count, used)
	}
}
