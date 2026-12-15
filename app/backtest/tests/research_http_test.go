//go:build integration

package tests

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	bt "github.com/agoXQ/QuantLab/app/backtest/pb"
	fp "github.com/agoXQ/QuantLab/app/formula/pb"
	"github.com/agoXQ/QuantLab/app/mcp/infrastructure/oauth"
	"github.com/agoXQ/QuantLab/app/mcp/interfaces/transport"
	sp "github.com/agoXQ/QuantLab/app/strategy/pb"
	user "github.com/agoXQ/QuantLab/app/user/pb"
	"github.com/google/uuid"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"google.golang.org/grpc"
)

type localAccount struct {
	user.UserServiceClient
	owner int64
}

func (a localAccount) GetUser(context.Context, *user.GetUserRequest, ...grpc.CallOption) (*user.GetUserResponse, error) {
	return &user.GetUserResponse{User: &user.User{Id: a.owner, Status: 1}}, nil
}

type localBearer struct {
	next             http.RoundTripper
	endpoint, access string
}

func (b localBearer) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.URL.String() != b.endpoint {
		return nil, http.ErrNotSupported
	}
	req := r.Clone(r.Context())
	req.Header.Set("Authorization", "Bearer "+b.access)
	return b.next.RoundTrip(req)
}

// Use the stock Go SDK as a transport probe. Neither Host behavior nor human
// approval is simulated as acceptance evidence. Only synthetic test accounts are used.
type researchHTTPS struct {
	store     oauth.Store
	principal oauth.Principal
	stopped   atomic.Bool
	server    *httptest.Server
	access    string
}

func researchTLS(t *testing.T, db *sql.DB, owner int64, tasks int) *researchHTTPS {
	t.Helper()
	h := &researchHTTPS{}
	mux := http.NewServeMux()
	h.server = httptest.NewTLSServer(mux)
	t.Cleanup(h.server.Close)
	s := oauth.Store{DB: db, Resource: h.server.URL + "/mcp", Secret: []byte(strings.Repeat("k", 32))}
	h.store = s
	mux.Handle("/oauth/", s.Handler())
	p := oauth.Principal{Owner: owner, Client: uuid.NewString(), Scopes: []string{"research:guide", "strategy:read", "strategy:write", "backtest:run", "backtest:read"}}
	_, e := db.Exec("INSERT INTO mcp.compute_limits VALUES($1,$2,now()+interval '1 hour')", p.Owner, tasks)
	check(t, e)
	h.principal = p
	return h
}
func (h *researchHTTPS) login(t *testing.T, tasks int, web string) {
	s, p := h.store, h.principal
	callback := "http://127.0.0.1:9101/callback"
	var code, v string
	if web != "" {
		p.Client, callback, v, code = h.authorize(t, web, tasks)
	} else {
		check(t, s.Register(p.Client, callback))
		v = strings.Repeat("X", 48)
		digest := sha256.Sum256([]byte(v))
		id, e := s.Begin(oauth.Login{Client: p.Client, Callback: callback, Resource: s.Resource, State: "state", Challenge: base64.RawURLEncoding.EncodeToString(digest[:]), Scopes: p.Scopes})
		check(t, e)
		_, e = s.Bind(id, p.Owner)
		check(t, e)
		dest, e := s.Decide(id, p.Owner, oauth.Decision{Approve: true, Minutes: 15, Tasks: tasks, Scopes: p.Scopes})
		check(t, e)
		u, e := url.Parse(dest)
		check(t, e)
		code = u.Query().Get("code")
	}
	res, e := h.server.Client().PostForm(h.server.URL+"/oauth/token", url.Values{"grant_type": {"authorization_code"}, "client_id": {p.Client}, "redirect_uri": {callback}, "resource": {s.Resource}, "code_verifier": {v}, "code": {code}})
	check(t, e)
	defer res.Body.Close()
	var pair struct {
		Access string `json:"access_token"`
	}
	check(t, json.NewDecoder(res.Body).Decode(&pair))
	if res.StatusCode != 200 || pair.Access == "" {
		t.Fatal("code exchange failed", res.StatusCode)
	}
	h.access = pair.Access
	check(t, s.DB.QueryRow("SELECT id FROM mcp.grants WHERE client_id=$1", p.Client).Scan(&p.Grant))
	h.principal = p
	var version int
	check(t, s.DB.QueryRow("SELECT COALESCE((to_jsonb(g)->>'confirmation_version')::int,0) FROM mcp.grants g WHERE id=$1", p.Grant).Scan(&version))
	if (web != "") != (version == 1) {
		t.Error("write consent version mismatch", version)
	}
}
func (h *researchHTTPS) serve(t *testing.T, client bt.BacktestServiceClient, conn *grpc.ClientConn) func() *mcp.ClientSession {
	s := h.store
	cfg := transport.Config{Formula: fp.NewFormulaServiceClient(conn), Strategy: sp.NewStrategyServiceClient(conn), SaveEnabled: true, DialogEnabled: true, Enabled: true, Resource: s.Resource, Origin: h.server.URL, Issuer: h.server.URL, Backtest: client, Auth: transport.AccountAuth(s, localAccount{owner: h.principal.Owner})}
	normal := transport.Handler(cfg, nil)
	cfg.StopCompare = true
	cfg.StopRuns = true
	cfg.SaveEnabled = false
	cfg.DrainOnly = true
	drain := transport.Handler(cfg, nil)
	h.server.Config.Handler.(*http.ServeMux).HandleFunc("/mcp", func(w http.ResponseWriter, r *http.Request) {
		if h.stopped.Load() {
			drain.ServeHTTP(w, r)
			return
		}
		normal.ServeHTTP(w, r)
	})
	return func() *mcp.ClientSession {
		c := &http.Client{Transport: localBearer{h.server.Client().Transport, s.Resource, h.access}, Timeout: 10 * time.Second}
		cs, e := mcp.NewClient(&mcp.Implementation{Name: "local-tool-probe", Version: "1"}, nil).Connect(t.Context(), &mcp.StreamableClientTransport{Endpoint: s.Resource, HTTPClient: c, MaxRetries: -1, DisableStandaloneSSE: true}, nil)
		check(t, e)
		if cs.InitializeResult().ProtocolVersion != "2025-11-25" {
			t.Fatal("inconsistent protocol negotiation")
		}
		t.Cleanup(func() { cs.Close() })
		return cs
	}
}
func (h *researchHTTPS) revoke(t *testing.T, cs *mcp.ClientSession) {
	var clean bool
	check(t, h.store.DB.QueryRow(`SELECT count(*) FILTER (WHERE action='backtest_report')>0
 AND count(*) FILTER (WHERE action LIKE 'resources/%' OR outcome='pending'
 OR to_jsonb(a)::text LIKE '%CLOSE >%' OR strpos(to_jsonb(a)::text,$1)>0)=0
 FROM mcp.audit_events a WHERE client_id=$2`, h.access, h.principal.Client).Scan(&clean))
	if !clean {
		t.Fatal("unexpected resource use, pending log or sensitive payload")
	}
	res, e := h.server.Client().PostForm(h.server.URL+"/oauth/revoke", url.Values{"client_id": {h.principal.Client}, "token": {h.access}})
	check(t, e)
	res.Body.Close()
	if res.StatusCode != 200 {
		t.Fatal("revoke", res.StatusCode)
	}
	if _, e = cs.ListTools(t.Context(), nil); e == nil {
		t.Fatal("active SDK session retained access")
	}
}
