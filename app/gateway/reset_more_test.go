package main

import (
	"context"
	"fmt"
	"github.com/agoXQ/QuantLab/app/gateway/internal/svc"
	"github.com/agoXQ/QuantLab/app/user/infrastructure/token"
	"github.com/lib/pq"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestResetDrift(t *testing.T) {
	for _, op := range []string{
		"update app_user set status=2 where id=1;update app_user set status=1 where id=1",
		"update app_user set email='other@example.org' where id=42;update app_user set email='user42@example.org' where id=42",
		"update app_user set password_hash='newer' where id=42",
	} {
		r := setupReset(t)
		tok, _ := r.issue(t)
		r.exec(t, op)
		r.call(t, "complete", form(tok, "new-password"), 410)
	}
}
func TestResetResendRaces(t *testing.T) {
	r := setupReset(t)
	prev, _ := r.issue(t)
	p := r.prepare(t)
	r.exec(t, "update auth_reset_link set issued_at=clock_timestamp()-interval '59 seconds'")
	r.call(t, "issue", p, 429)
	r.exec(t, "update auth_reset_link set issued_at=clock_timestamp()-interval '60 seconds'")
	r.exec(t, "alter table auth_reset_audit add constraint no_replace check (result<>'REPLACED')")
	r.call(t, "issue", p, 503)
	r.exec(t, "alter table auth_reset_audit drop constraint no_replace")
	r.call(t, "inspect", obj{"token": prev}, 200)
	statuses := make(chan int, 2)
	var wg sync.WaitGroup
	for range 2 {
		wg.Add(1)
		go func() { defer wg.Done(); code, _ := r.post("admin/password-reset/issue", p); statuses <- code }()
	}
	wg.Wait()
	a, b := <-statuses, <-statuses
	if !(a == 200 && b == 409 || a == 409 && b == 200) {
		t.Fatal(a, b)
	}
	r.call(t, "inspect", obj{"token": prev}, 410)
}
func TestResetBadInputs(t *testing.T) {
	r := setupReset(t)
	tok, _ := r.issue(t)
	wrong := form(tok, "new-password")
	wrong["confirmation"] = "no"
	r.call(t, "complete", wrong, 422)
	r.call(t, "inspect", obj{"token": tok + "a"}, 410)
	r.call(t, "complete", form(tok, strings.Repeat("文", 25)), 422)
	r.call(t, "complete", form(tok, strings.Repeat("文", 24)), 200)
}
func TestResetAuditRetention(t *testing.T) {
	r := setupReset(t)
	tok, _ := r.issue(t)
	r.exec(t, "update auth_reset_link set expires_at=now()-interval '5 seconds';update auth_reset_audit set at=now()-interval '100 days';insert into auth_reset_audit(request_id,action,result,actor_type,at) values(gen_random_uuid(),'issue','START','ADMIN',now()-interval '100 days')")
	sql, err := os.ReadFile("../../deploy/production/reset_maintenance.sql")
	if err != nil {
		t.Fatal(err)
	}
	r.exec(t, string(sql))
	var n int
	if err = r.db.QueryRow("select count(*) from auth_reset_audit").Scan(&n); err != nil || n != 1 {
		t.Fatal(n, err)
	}
	r.call(t, "inspect", obj{"token": tok}, 410)
}
func TestResetSQLRevoked(t *testing.T) {
	t.Setenv("QUANTLAB_SQL_ENABLED", "true")
	t.Setenv("QUANTLAB_SQL_ORIGIN", sqlSite)
	j := token.MustNewJWTIssuer(token.Config{Secret: sqlSecret})
	h, _ := gatewayHTTP(&svc.ServiceContext{TokenVerifier: j, User: &sqlUsers{state: "revoked"}})
	checkSQL(t, h, sqlPOST("query", sqlToken(t, j, 42)), 401, "LOGIN_REQUIRED")
}
func TestResetProxyInput(t *testing.T) {
	r := setupReset(t)
	for _, tc := range []struct {
		json   string
		extra  string
		status int
	}{
		{`{"email":"one","email":"two"}`, "", 400},
		{`{"email":"user42@example.org","extra":true}`, "", 400},
		{`{"email":"user42@example.org"}`, "?", 403},
		{fmt.Sprintf(`{"email":"%s"}`, strings.Repeat("x", 8200)), "", 400},
	} {
		req := httptest.NewRequest("POST", "/api/v1/admin/password-reset/lookup"+tc.extra, strings.NewReader(tc.json))
		req.Header.Set("Origin", sqlSite)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+r.admin)
		w := httptest.NewRecorder()
		r.handler.ServeHTTP(w, req)
		if w.Code != tc.status {
			t.Errorf("expected %d got %d", tc.status, w.Code)
		}
	}
}
func TestResetUnknownCredentialFormat(t *testing.T) {
	r := setupReset(t)
	tok, _ := r.issue(t)
	// The time window is checked at the final write, not on form open.
	r.exec(t, "update auth_reset_link set expires_at=clock_timestamp()+interval '1 second'")
	r.call(t, "inspect", obj{"token": tok}, 200)
	time.Sleep(time.Second)
	r.call(t, "complete", form(tok, "new-password"), 410)
}
func TestResetIssuerDisabled(t *testing.T) {
	r := setupReset(t)
	r.exec(t, "update app_user set status=0 where id=1")
	r.call(t, "lookup", obj{"email": "user42@example.org"}, 403)
}
func TestResetHashFailure(t *testing.T) {
	r := setupReset(t)
	r.exec(t, "update app_user set password_hash='not-a-credential' where id=42")
	tok, _ := r.issue(t)
	r.call(t, "complete", form(tok, "valid-user-pass"), 503)
}
func TestResetRestrictedRole(t *testing.T) {
	r := setupReset(t)
	var ok bool
	if err := r.db.QueryRow("select exists(select from information_schema.columns where table_name='auth_reset_policy' and column_name='lock_marker')").Scan(&ok); err != nil || !ok {
		t.Fatal("policy lock requires a non-authority grant")
	}
	// A transaction-local role tests the real grants without creating a login.
	tx, err := r.db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if _, err = tx.Exec("create role reset_probe nologin"); err != nil {
		t.Fatal(err)
	}
	grant, err := os.ReadFile("../../deploy/production/reset_grants.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = tx.Exec(strings.ReplaceAll(string(grant), `:"runtime"`, "reset_probe")); err != nil {
		t.Fatal(err)
	}
	if _, err = tx.Exec("set local role reset_probe"); err != nil {
		t.Fatal(err)
	}
	if _, err = tx.Exec("select revision,protected_ids from auth_reset_policy for share"); err != nil {
		t.Fatal(err)
	}
	if _, err = tx.Exec("insert into auth_reset_audit(request_id,action,result,actor_type) values(gen_random_uuid(),'lookup','START','ADMIN')"); err != nil {
		t.Fatal(err)
	}
	if err = tx.QueryRow(`select has_table_privilege('auth_reset_audit','UPDATE,DELETE,SELECT') or has_column_privilege('auth_reset_policy','enabled','UPDATE')`).Scan(&ok); err != nil || ok {
		t.Fatal("runtime can change policy or read audit", err)
	}
}
func TestResetManifestCAS(t *testing.T) {
	r := setupReset(t)
	r.exec(t, "update auth_reset_policy set enabled=false")
	var revision int64
	if e := r.db.QueryRow("select revision from auth_reset_policy").Scan(&revision); e != nil {
		t.Fatal(e)
	}
	raw, e := os.ReadFile(os.Getenv("QUANTLAB_RESET_POLICY_FILE"))
	if e != nil {
		t.Fatal(e)
	}
	data, e := os.ReadFile("../../deploy/production/reset_activate.sql")
	if e != nil {
		t.Fatal(e)
	}
	script := strings.ReplaceAll(string(data), ":'manifest'", pq.QuoteLiteral(string(raw)))
	script = strings.ReplaceAll(script, ":'expected_revision'", fmt.Sprint(revision))
	r.exec(t, script)
	r.query(t)
	// Run stale migration on a private connection so an aborted transaction
	// can't leak into the fixture's pool.
	conn, e := r.db.Conn(context.Background())
	if e != nil {
		t.Fatal(e)
	}
	defer conn.Close()
	if _, e = conn.ExecContext(context.Background(), script); e == nil {
		t.Fatal("stale activation accepted")
	}
	if _, e = conn.ExecContext(context.Background(), "ROLLBACK"); e != nil {
		t.Fatal(e)
	}
}

func TestResetConcurrentClose(t *testing.T) {
	for _, op := range []string{"issue", "revoke"} {
		t.Run(op, func(t *testing.T) {
			r := setupReset(t)
			tok, id := r.issue(t)
			params := obj{"target_id": "42", "issue_id": id}
			if op == "issue" {
				r.exec(t, "update auth_reset_link set issued_at=clock_timestamp()-interval '61 seconds'")
				params = r.prepare(t)
			}
			done := make(chan int, 1)
			go func() { status, _ := r.post("password-reset/complete", form(tok, "rotated-secret")); done <- status }()
			admin, _ := r.post("admin/password-reset/"+op, params)
			user := <-done
			var state string
			var v int
			if err := r.db.QueryRow("select state, session_version from app_user join auth_reset_link on target_id=id where id=42").Scan(&state, &v); err != nil {
				t.Fatal(err)
			}
			if user == 200 && admin == 409 && state == "USED" && v == 1 {
				return
			}
			if user == 410 && admin == 200 && v == 0 && ((op == "issue" && state == "PENDING") || (op == "revoke" && state == "REVOKED")) {
				return
			}
			t.Fatalf("inconsistent result user=%d admin=%d link=%s version=%d", user, admin, state, v)
		})
	}
}

func TestResetConsumptionFailure(t *testing.T) {
	r := setupReset(t)
	tok, _ := r.issue(t)
	r.exec(t, "alter table auth_reset_link add constraint no_use check(state<>'USED')")
	defer r.exec(t, "alter table auth_reset_link drop constraint no_use")
	r.call(t, "complete", form(tok, "changed-password"), 503)
	r.call(t, "inspect", obj{"token": tok}, 200)
	var ok bool
	if err := r.db.QueryRow("select session_version=0 and eligibility_version=0 from app_user where id=42").Scan(&ok); err != nil || !ok {
		t.Fatal("credential change not rolled back", err)
	}
}

func TestResetUTC(t *testing.T) {
	r := setupReset(t)
	r.db.SetMaxOpenConns(1)
	r.exec(t, "set time zone 'Asia/Shanghai'")
	tok, _ := r.issue(t)
	res := r.call(t, "inspect", obj{"token": tok}, 200)
	if !strings.HasSuffix(res["expires_at"].(string), "Z") {
		t.Error("expected UTC expiry")
	}
}
func TestResetLimitWindow(t *testing.T) {
	r := setupReset(t)
	for range 30 {
		r.call(t, "inspect", obj{"token": "bad"}, 410)
	}
	r.call(t, "inspect", obj{"token": "bad"}, 429)
	r.query(t)
}

func TestResetRemaining(t *testing.T) {
	l := resetLimiter{seen: map[string][]time.Time{}}
	now := time.Now()
	for range 30 {
		if l.retryAfter("a", now) != 0 {
			t.Fatal("premature limit")
		}
	}
	if l.retryAfter("a", now.Add(59*time.Second)) != 1 || l.retryAfter("a", now.Add(time.Minute)) != 0 {
		t.Fatal("invalid retry window")
	}
}
