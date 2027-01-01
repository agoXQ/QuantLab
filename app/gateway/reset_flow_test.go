package main

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"github.com/agoXQ/QuantLab/app/gateway/internal/svc"
	app "github.com/agoXQ/QuantLab/app/user/application/passwordreset"
	"github.com/agoXQ/QuantLab/app/user/infrastructure/password"
	pg "github.com/agoXQ/QuantLab/app/user/infrastructure/repository/postgres"
	"github.com/agoXQ/QuantLab/app/user/infrastructure/token"
	"github.com/agoXQ/QuantLab/app/user/interfaces/reset"
	wire "github.com/agoXQ/QuantLab/pkg/resetwire"
	_ "github.com/lib/pq"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
)

type obj = map[string]any
type rig struct {
	db      *sql.DB
	handler http.Handler
	jwt     *token.JWTIssuer
	admin   string
}

func setupReset(t *testing.T) *rig {
	t.Helper()
	dsn := os.Getenv("RESET_TEST_DSN")
	if dsn == "" {
		t.Skip("requires dedicated reset_flows db")
	}
	db, e := sql.Open("postgres", dsn)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { db.Close() })
	var name string
	if e = db.QueryRow("select current_database()").Scan(&name); e != nil || name != "reset_flows" {
		t.Fatal("isolated fixture required", e)
	}
	if e = pg.EnsureSchema(context.Background(), db); e != nil {
		t.Fatal(e)
	}
	hash, _ := password.NewBcryptHasher(4).Hash("prior-password")
	if _, e = db.Exec("truncate app_user, auth_reset_audit, auth_reset_link,auth_reset_limit"); e != nil {
		t.Fatal(e)
	}
	if _, e = db.Exec("insert into app_user(id,username,email,password_hash) select n,'person'||n,'user'||n||'@example.org',$1 from unnest(array[1,2,42,43]) n", hash); e != nil {
		t.Fatal(e)
	}
	j := token.MustNewJWTIssuer(token.Config{Secret: sqlSecret})
	c := resetConfig(t)
	if _, e = db.Exec("update auth_reset_policy set enabled=true,protected_ids='{1,2}',config_digest=$1", c.Digest); e != nil {
		t.Fatal(e)
	}
	server, e := reset.Listen(c, &app.Service{Store: pg.ResetStore{DB: db, ConfigDigest: c.Digest, ProtectedIDs: c.ProtectedIDs}, Origin: c.Origin, Key: bytes.Repeat([]byte{3}, 32), Hash: password.NewBcryptHasher(4)}, j)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { server.Close() })
	h, _ := gatewayHTTP(&svc.ServiceContext{TokenVerifier: j, User: &sqlUsers{}})
	return &rig{db, h, j, sqlToken(t, j, 1)}
}
func (r *rig) post(path string, data obj) (int, obj) {
	raw, _ := json.Marshal(data)
	req := httptest.NewRequest("POST", "/api/v1/"+path, bytes.NewReader(raw))
	req.Header.Set("Origin", sqlSite)
	req.Header.Set("Content-Type", "application/json")
	if strings.HasPrefix(path, "admin/") {
		req.Header.Set("Authorization", "Bearer "+r.admin)
	}
	w := httptest.NewRecorder()
	r.handler.ServeHTTP(w, req)
	var out struct {
		Data   obj
		Reason string
	}
	json.Unmarshal(w.Body.Bytes(), &out)
	if out.Data == nil {
		out.Data = obj{"error": out.Reason}
	}
	return w.Code, out.Data
}
func (r *rig) call(t *testing.T, op string, in obj, want int) obj {
	t.Helper()
	path := "admin/password-reset/" + op
	if op == "inspect" || op == "complete" {
		path = "password-reset/" + op
	}
	status, data := r.post(path, in)
	if status != want {
		t.Fatalf("%s expected %d got %d (%v)", op, want, status, data["error"])
	}
	return data
}
func (r *rig) query(t *testing.T) obj {
	return r.call(t, "lookup", obj{"email": "User42@example.org"}, 200)
}
func (r *rig) prepare(t *testing.T) obj {
	q := r.query(t)
	var prev any
	if rec, ok := q["latest"].(obj); ok {
		prev = rec["issue_id"]
	}
	return obj{"email": "user42@example.org", "target_id": "42", "proof": q["proof"], "proof_until": q["proof_until"], "previous_id": prev, "verified": true, "method": "PRIOR_PRIVATE", "reason": "FORGOT", "admin_password": "prior-password"}
}
func (r *rig) issue(t *testing.T) (string, any) {
	data := r.call(t, "issue", r.prepare(t), 200)
	link, _ := data["link"].(string)
	prefix := sqlSite + "/reset-password#token="
	if !strings.HasPrefix(link, prefix) || len(link) != len(prefix)+43 {
		t.Fatal("invalid link")
	}
	return link[len(prefix):], data["latest"].(obj)["issue_id"]
}
func (r *rig) exec(t *testing.T, q string) {
	t.Helper()
	if _, err := r.db.Exec(q); err != nil {
		t.Fatal(err)
	}
}
func form(tok, pass string) obj { return obj{"token": tok, "password": pass, "confirmation": pass} }
func TestResetFlows(t *testing.T) {
	cases := map[string]func(*testing.T, *rig){
		"lookup": func(t *testing.T, r *rig) {
			q := r.query(t)
			if q["target_id"] != "42" || q["eligible"] != true || q["proof"] == nil || strings.Contains(fmt.Sprint(q), "user42@") {
				t.Fatal("unexpected target disclosure")
			}
			for _, id := range []int{1, 2} {
				if r.call(t, "lookup", obj{"email": fmt.Sprintf("user%d@example.org", id)}, 200)["eligible"] != false {
					t.Fatal("privileged target")
				}
			}
			if r.call(t, "lookup", obj{"email": "none@example.org"}, 200)["found"] != false {
				t.Fatal("missing user")
			}
			r.admin = sqlToken(t, r.jwt, 43)
			r.call(t, "lookup", obj{"email": "user42@example.org"}, 403)
		},
		"reauth": func(t *testing.T, r *rig) {
			p := r.prepare(t)
			p["target_id"] = "43"
			r.call(t, "issue", p, 409)
			p = r.prepare(t)
			p["verified"] = false
			r.call(t, "issue", p, 400)
			p["verified"] = true
			p["admin_password"] = "wrong"
			for range 5 {
				r.call(t, "issue", p, 403)
			}
			r.call(t, "issue", p, 429)
		},
		"replace": func(t *testing.T, r *rig) {
			tok, id := r.issue(t)
			p := r.prepare(t)
			r.call(t, "issue", p, 429)
			r.exec(t, "update auth_reset_link set issued_at=clock_timestamp()-interval '60 seconds'")
			next, _ := r.issue(t)
			r.call(t, "inspect", obj{"token": tok}, 410)
			r.call(t, "revoke", obj{"target_id": "42", "issue_id": id}, 409)
			r.call(t, "inspect", obj{"token": next}, 200)
		},
		"revoke": func(t *testing.T, r *rig) {
			tok, id := r.issue(t)
			for range 2 {
				r.call(t, "revoke", obj{"target_id": "42", "issue_id": id}, 200)
			}
			r.call(t, "complete", form(tok, "different"), 410)
		},
		"eligibility": func(t *testing.T, r *rig) {
			tok, _ := r.issue(t)
			r.exec(t, "update app_user set status=2 where id=42;update app_user set status=1 where id=42")
			r.call(t, "inspect", obj{"token": tok}, 410)
		},
		"preview": func(t *testing.T, r *rig) {
			tok, _ := r.issue(t)
			for range 2 {
				r.call(t, "inspect", obj{"token": tok}, 200)
			}
			for _, n := range []int{7, 73} {
				r.call(t, "complete", form(tok, strings.Repeat("a", n)), 422)
			}
			r.call(t, "complete", form(tok, "prior-password"), 422)
			r.exec(t, "update auth_reset_link set expires_at=clock_timestamp()")
			r.call(t, "complete", form(tok, "different"), 410)
		},
		"race": func(t *testing.T, r *rig) {
			tok, id := r.issue(t)
			var wg sync.WaitGroup
			ch := make(chan int, 2)
			for _, pass := range []string{"changed1", "changed2"} {
				wg.Add(1)
				go func() { defer wg.Done(); s, _ := r.post("password-reset/complete", form(tok, pass)); ch <- s }()
			}
			wg.Wait()
			x, y := <-ch, <-ch
			if x+y != 610 || x*y != 82000 {
				t.Fatal(x, y)
			}
			r.call(t, "revoke", obj{"target_id": "42", "issue_id": id}, 409)
			var v int
			if e := r.db.QueryRow("select session_version from app_user where id=42").Scan(&v); e != nil || v != 1 {
				t.Fatal("version not atomic", v, e)
			}
		},
		"audit": func(t *testing.T, r *rig) {
			tok, _ := r.issue(t)
			r.exec(t, "alter table auth_reset_audit add constraint test_failure check (action <> 'complete' or result <> 'OK')")
			defer r.exec(t, "alter table auth_reset_audit drop constraint test_failure")
			r.call(t, "complete", form(tok, "changed!"), 503)
			r.call(t, "inspect", obj{"token": tok}, 200)
			var v int
			if e := r.db.QueryRow("select session_version from app_user where id=42").Scan(&v); e != nil || v != 0 {
				t.Fatal("partial change")
			}
		},
		"audit_down": func(t *testing.T, r *rig) {
			r.exec(t, "alter table auth_reset_audit add constraint reject_record check(false)")
			defer r.exec(t, "alter table auth_reset_audit drop constraint reject_record")
			r.call(t, "lookup", obj{"email": "user42@example.org"}, 503)
		},
	}
	for name, test := range cases {
		t.Run(name, func(t *testing.T) { test(t, setupReset(t)) })
	}
}

func resetConfig(t *testing.T) wire.Config {
	for _, key := range []string{"MCP_QUOTA_ADMIN_ID", "QUANTLAB_OPS_VIEWER_IDS", "QUANTLAB_GRAFANA_EDITOR_IDS"} {
		t.Setenv(key, "1")
	}
	dir, e := os.MkdirTemp("/tmp", "reset-")
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	if e = os.WriteFile(dir+"/policy", []byte(`{"protected_ids":[1,2],"version":1,"sources_digest":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}`), 0600); e != nil {
		t.Fatal(e)
	}
	t.Setenv("QUANTLAB_RESET_ENABLED", "true")
	t.Setenv("QUANTLAB_RESET_ORIGIN", sqlSite)
	t.Setenv("QUANTLAB_RESET_SOCKET", dir+"/socket")
	t.Setenv("QUANTLAB_RESET_POLICY_FILE", dir+"/policy")
	c, e := wire.Load()
	if e != nil {
		t.Fatal(e)
	}
	return c
}
