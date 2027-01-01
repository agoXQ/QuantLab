//go:build resetbrowser

package main

import (
	"bytes"
	"context"
	u "github.com/agoXQ/QuantLab/app/user/application/user"
	"github.com/agoXQ/QuantLab/app/user/infrastructure/password"
	pg "github.com/agoXQ/QuantLab/app/user/infrastructure/repository/postgres"
	"github.com/agoXQ/QuantLab/app/user/infrastructure/token"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Only run against the dedicated disposable fixture. The frontend drives the
// gateway, local Unix socket and PostgreSQL, including a lost response.
func TestResetBrowser(t *testing.T) {
	script := os.Getenv("RESET_BROWSER_TEST")
	if !filepath.IsAbs(script) {
		t.Fatal("provide absolute path to scripts/password-reset-live.browser.mjs")
	}
	for _, mode := range []string{"success", "lost", "revoke"} {
		t.Run(mode, func(t *testing.T) {
			r := setupReset(t)
			hr := httptest.NewServer(r.handler)
			defer hr.Close()
			ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
			defer cancel()
			cmd := exec.CommandContext(ctx, "node", script)
			cmd.Dir = filepath.Dir(filepath.Dir(script))
			cmd.Env = append(os.Environ(), "RESET_HTTP="+hr.URL, "RESET_CASE="+mode)
			cmd.Stdin = strings.NewReader(r.admin)
			output, e := cmd.CombinedOutput()
			if e != nil {
				if bytes.Contains(output, []byte("token=")) || bytes.Contains(output, []byte(r.admin)) {
					t.Fatal("redacted private browser failure")
				}
				t.Fatalf("browser: %s %v", output, e)
			}
			a := u.NewService(u.Dependencies{Users: pg.NewUserRepository(r.db), Tokens: r.jwt, Hasher: password.NewBcryptHasher(4), RefreshVerifier: token.NewRefreshVerifier(r.jwt)})
			_, err := a.Login(ctx, u.LoginRequest{Email: "user42@example.org", Password: "browser-new-password"})
			if (err == nil) != (mode != "revoke") {
				t.Fatal("unexpected password after browser flow")
			}
			var n int
			if e = r.db.QueryRow("select count(*) from auth_reset_audit where action='complete' and result='OK'").Scan(&n); e != nil || mode == "revoke" && n != 0 || mode != "revoke" && n != 1 {
				t.Fatal(n, e)
			}
		})
	}
}
