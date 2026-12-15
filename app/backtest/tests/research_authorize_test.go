//go:build integration

package tests

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/agoXQ/QuantLab/app/gateway/interfaces/handler"
	cp "github.com/agoXQ/QuantLab/app/mcp/pb"
	"github.com/google/uuid"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"google.golang.org/grpc"
)

func (h *researchHTTPS) gateway(t *testing.T, conn *grpc.ClientConn) string {
	web := httptest.NewServer(handler.ConfirmationFixture(cp.NewMCPControlClient(conn), h.principal.Owner))
	t.Cleanup(web.Close)
	return web.URL
}

func (h *researchHTTPS) browser(t *testing.T, web, path, action, client string, tasks int) bool {
	t.Helper()
	root := os.Getenv("MCP_BROWSER_ROOT")
	if root == "" {
		return false
	}
	cmd := exec.CommandContext(t.Context(), "node", "scripts/mcp.save.mjs", web, path, action, fmt.Sprint(h.principal.Owner), client, fmt.Sprint(tasks))
	cmd.Dir = root
	if err := cmd.Run(); err != nil {
		t.Fatal("local website decision failed", action, err)
	}
	return true
}

func controlRequest(t *testing.T, endpoint, body string) string {
	t.Helper()
	method := "GET"
	if body != "" {
		method = "POST"
	}
	req, e := http.NewRequestWithContext(t.Context(), method, endpoint, strings.NewReader(body))
	check(t, e)
	req.Header.Set("Origin", "https://ql.example")
	req.Header.Set("X-QuantLab-Control", "1")
	req.Header.Set("Content-Type", "application/json")
	r, e := http.DefaultClient.Do(req)
	check(t, e)
	defer r.Body.Close()
	if r.StatusCode != 200 {
		t.Fatal("website control status", r.StatusCode)
	}
	var result struct {
		Data struct {
			Redirect string `json:"redirect_uri"`
		} `json:"data"`
	}
	check(t, json.NewDecoder(r.Body).Decode(&result))
	return result.Data.Redirect
}

// Register one loopback client. A refusal must deliver state without a
// code and must leave no grant. Approval uses an independent PKCE request.
func (h *researchHTTPS) authorize(t *testing.T, web string, tasks int) (client, callback, verifier, code string) {
	replies := make(chan url.Values, 2)
	listener := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/callback" {
			http.NotFound(w, r)
			return
		}
		select {
		case replies <- r.URL.Query():
		default:
			w.WriteHeader(409)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		fmt.Fprint(w, "Local callback received")
	}))
	defer listener.Close()
	callback = listener.URL + "/callback"
	c := *h.server.Client()
	c.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	reg, e := c.Post(h.server.URL+"/oauth/register", "application/json", strings.NewReader(fmt.Sprintf(`{"redirect_uris":[%q],"token_endpoint_auth_method":"none"}`, callback)))
	check(t, e)
	defer reg.Body.Close()
	var registered struct {
		ID string `json:"client_id"`
	}
	check(t, json.NewDecoder(reg.Body).Decode(&registered))
	if reg.StatusCode != 201 || registered.ID == "" {
		t.Fatal("registration failed")
	}
	client = registered.ID
	for _, action := range []string{"deny", "approve"} {
		state := uuid.NewString()
		verifier = uuid.NewString() + uuid.NewString()
		digest := sha256.Sum256([]byte(verifier))
		q := url.Values{"client_id": {client}, "resource": {h.store.Resource}, "response_type": {"code"}, "scope": {strings.Join(h.principal.Scopes, " ")}, "state": {state}, "redirect_uri": {callback}, "code_challenge_method": {"S256"}, "code_challenge": {base64.RawURLEncoding.EncodeToString(digest[:])}}
		r, e := c.Get(h.server.URL + "/oauth/authorize?" + q.Encode())
		check(t, e)
		r.Body.Close()
		path := r.Header.Get("Location")
		id := strings.TrimPrefix(path, "/mcp/authorize/")
		if r.StatusCode != 302 || uuid.Validate(id) != nil {
			t.Fatal("expected consent redirect")
		}
		if !h.browser(t, web, path, action, client, tasks) {
			endpoint := web + "/api/v1/mcp/consents/" + id
			controlRequest(t, endpoint, "")
			data, _ := json.Marshal(evidenceMap{"approve": action == "approve", "scopes": h.principal.Scopes, "minutes": 60, "tasks": tasks, "confirmation_version": 1})
			target := controlRequest(t, endpoint+"/decision", string(data))
			if !strings.HasPrefix(target, callback+"?") {
				t.Fatal("wrong callback")
			}
			res, e := http.Get(target)
			check(t, e)
			res.Body.Close()
		}
		select {
		case reply := <-replies:
			if reply.Get("state") != state {
				t.Fatal("wrong callback state")
			}
			code = reply.Get("code")
			if action == "deny" {
				var count int
				check(t, h.store.DB.QueryRow("SELECT count(*) FROM mcp.grants WHERE client_id=$1", client).Scan(&count))
				if count != 0 || code != "" || reply.Get("error") != "access_denied" {
					t.Fatal("denial issued credentials")
				}
			} else if code == "" || reply.Get("error") != "" {
				t.Fatal("approval did not yield code")
			}
		case <-time.After(3 * time.Second):
			t.Fatal("missing local callback")
		}
	}
	return
}

func (h *researchHTTPS) revokeWebsite(t *testing.T, web string, cs *mcp.ClientSession) {
	if !h.browser(t, web, "/settings/mcp", "revoke", h.principal.Client, 0) {
		controlRequest(t, web+"/api/v1/mcp/grants/"+h.principal.Grant+"/revoke", "{}")
	}
	var revoked bool
	check(t, h.store.DB.QueryRow("SELECT revoked_at IS NOT NULL FROM mcp.grants WHERE id=$1", h.principal.Grant).Scan(&revoked))
	if !revoked {
		t.Fatal("website failed to revoke grant")
	}
	if _, e := cs.ListTools(t.Context(), nil); e == nil {
		t.Fatal("website revocation left session active")
	}
	// Original audit checks and idempotent OAuth revocation still apply.
	h.revoke(t, cs)
}
