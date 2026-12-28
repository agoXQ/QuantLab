//go:build browser

package console

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	osexec "os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// The browser paths exercise the built application against disposable
// databases. The loopback adapter supplies only the gateway identity, not SQL data.
func TestBrowserExecutorPG(t *testing.T) {
	fe := os.Getenv("QL_SQL_FE_ROOT")
	if !filepath.IsAbs(fe) {
		t.Fatal("set QL_SQL_FE_ROOT to the absolute path of the built frontend")
	}
	for _, file := range []string{"dist/index.html", "node_modules/playwright/package.json"} {
		if _, err := os.Stat(filepath.Join(fe, file)); err != nil {
			t.Fatal("frontend missing", file)
		}
	}
	dist, err := os.OpenRoot(filepath.Join(fe, "dist"))
	if err != nil {
		t.Fatal("cannot open frontend dist")
	}
	defer dist.Close()
	runBrowserExecutor(t, setup(t), dist, fe)
}

func TestBrowserDirectPG(t *testing.T) {
	fe := os.Getenv("QL_SQL_FE_ROOT")
	if !filepath.IsAbs(fe) {
		t.Fatal("set QL_SQL_FE_ROOT to built frontend")
	}
	dist, err := os.OpenRoot(filepath.Join(fe, "dist"))
	if err != nil {
		t.Fatal(err)
	}
	defer dist.Close()
	runBrowserExecutor(t, directLab(t), dist, fe)
}

func runBrowserExecutor(t *testing.T, l *lab, dist *os.Root, fe string) {
	var version int
	if err := l.db.QueryRow("SHOW server_version_num").Scan(&version); err != nil || version/10000 != 16 {
		t.Fatal("expected disposable PostgreSQL 16")
	}
	t.Logf("server_version_num=%d", version)
	l.s.onLocked = func(d time.Duration) { t.Logf("write lock window %s", d) }
	credential := secret()
	server := browserServer(t, l.s, dist, credential)
	defer server.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 75*time.Second)
	defer cancel()
	cmd := osexec.CommandContext(ctx, "node", "../../scripts/browser.cjs")
	// The browser runner needs neither the PG DSN nor any real credentials.
	cmd.Env = []string{"QL_SQL_FE_ROOT=" + fe, "BROWSER_BASE=" + server.URL}
	for _, key := range []string{"PATH", "HOME", "TMPDIR", "PLAYWRIGHT_BROWSERS_PATH", "LANG"} {
		if v := os.Getenv(key); v != "" {
			cmd.Env = append(cmd.Env, key+"="+v)
		}
	}
	cmd.Stdin = strings.NewReader(credential)
	cmd.Stdout = os.Stdout // Fixed progress labels only. Never echo Playwright diagnostics.
	if err := cmd.Run(); err != nil {
		t.Fatal("browser integration failed", err)
	}
	if l.value() != "已核对" {
		t.Fatal("expected the updated row to survive cancelled deletion")
	}
	var receipts int
	if err := l.db.QueryRow("SELECT count(*) FROM ql_console.receipt WHERE state='APPLIED'").Scan(&receipts); err != nil || receipts != 1 {
		t.Fatal("expected exactly one APPLIED receipt")
	}
	t.Log("database readback and single receipt verified")
}

func browserServer(t *testing.T, s *Service, dist *os.Root, credential string) *httptest.Server {
	t.Helper()
	assets := http.FileServerFS(dist.FS())
	const prefix = "/api/v1/admin/sql/"
	var origin string
	stub := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.RemoteAddr, "127.0.0.1:") || "http://"+r.Host != origin {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		if r.Method == http.MethodGet {
			if r.URL.Path == "/admin/sql" {
				http.ServeFileFS(w, r, dist.FS(), "index.html")
				return
			}
			assets.ServeHTTP(w, r)
			return
		}
		if r.Method != http.MethodPost || !strings.HasPrefix(r.URL.Path, prefix) ||
			r.Header.Get("Authorization") != "Bearer "+credential || r.Header.Get("Origin") != origin ||
			r.Header.Get("X-QuantLab-Control") != "1" || r.Header.Get("Content-Type") != "application/json" {
			t.Error("SQL request failed local identity or request-header checks")
			w.WriteHeader(http.StatusForbidden)
			return
		}
		r.Header.Set("X-Actor", "1")
		r.Header.Set("X-Token-Id", strings.Repeat("a", 64))
		r.Header.Set("X-Token-Expires", fmt.Sprint(time.Now().Add(10*time.Minute).Unix()))
		r.Header.Set("Origin", s.cfg.Origin)
		r.Header.Set("X-Request-Id", newID())
		r.URL.Path = "/" + strings.TrimPrefix(r.URL.Path, prefix)
		s.ServeHTTP(w, r)
	})
	server := httptest.NewUnstartedServer(stub)
	if !strings.HasPrefix(server.Listener.Addr().String(), "127.0.0.1:") {
		server.Listener.Close()
		t.Fatal("expected IPv4 loopback")
	}
	origin = "http://" + server.Listener.Addr().String()
	server.Start()
	return server
}
