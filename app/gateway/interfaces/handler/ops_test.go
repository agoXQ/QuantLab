package handler

import (
	"fmt"
	"github.com/agoXQ/QuantLab/app/gateway/internal/svc"
	"github.com/agoXQ/QuantLab/app/ops"
	"github.com/gin-gonic/gin"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

func TestOpsAccess(t *testing.T) {
	t.Setenv("MCP_PUBLIC_ORIGIN", "https://ql.example")
	t.Setenv("MCP_CONTROL_ADDR", "")
	u := &mockQuotaUser{active: 1}
	r := gin.New()
	r.Use(func(c *gin.Context) { c.Set("gateway_caller_id", int64(7)) })
	NewHandler(&svc.ServiceContext{User: u}).RegisterAll(r.Group(""))
	call := func(method, path, origin string, code int, contains string) {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(method, "/admin/observability/"+path, strings.NewReader("{}"))
		req.Header.Set("Origin", origin)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-QuantLab-Control", "1")
		r.ServeHTTP(w, req)
		if w.Code != code || !strings.Contains(w.Body.String(), contains) || w.Header().Get("Cache-Control") != "no-store" {
			t.Errorf("%s got %d %s", path, w.Code, w.Body.String())
		}
	}
	for _, quota := range []string{"7", "8"} {
		t.Setenv("MCP_QUOTA_ADMIN_ID", quota)
		for _, ids := range []string{"", "8", "7,bad", "7,9"} {
			t.Setenv("QUANTLAB_OPS_VIEWER_IDS", ids)
			if ids == "7,9" {
				call("GET", "access", "", 200, "true")
				call("POST", "dashboard", "https://wrong", 403, "")
				call("POST", "database", "https://wrong", 403, "")
			} else {
				call("GET", "access", "", 200, "false")
				call("POST", "logs/search", "https://ql.example", 403, "")
				call("POST", "database", "https://ql.example", 403, "")
			}
		}
	}
	u.active = 0
	call("POST", "dashboard", "https://ql.example", 403, "")
}

func TestOpsSocketRollback(t *testing.T) {
	dir, e := os.MkdirTemp("/tmp", "ops-")
	if e != nil {
		t.Fatal(e)
	}
	defer os.Remove(dir)
	path := dir + "/q"
	t.Setenv("QUANTLAB_OPS_SOCKET", path)
	t.Setenv("QUANTLAB_OPS_ORIGIN", "https://ql.example")
	t.Setenv("QUANTLAB_OPS_VIEWER_IDS", "7")
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/database" {
			fmt.Fprint(w, `{"code":0,"data":{"thresholdMs":1000}}`)
			return
		}
		if strings.Contains(r.URL.String(), "QLOPS_PRIVATE") {
			t.Error("query leaked")
		}
		fmt.Fprintf(w, `{"status":"success","data":{"result":[{"stream":{"kind":"task","environment":"production"},"values":[["%d","sync /path?key=QLOPS_PRIVATE"]]}]}}`, time.Now().Add(-time.Second).UnixNano())
	}))
	defer up.Close()
	t.Setenv("QL_DB_MONITOR", up.URL)
	ln, e := net.Listen("unix", path)
	if e != nil {
		t.Fatal(e)
	}
	srv := &http.Server{Handler: ops.New(up.URL, up.URL)}
	go srv.Serve(ln)
	defer srv.Close()
	r := gin.New()
	actor := int64(0)
	r.Use(func(c *gin.Context) { c.Set("gateway_caller_id", actor) })
	NewHandler(&svc.ServiceContext{User: &mockQuotaUser{active: 1}}).registerOps(r.Group(""))
	route := "/admin/observability/logs/search"
	check := func(code int, body, expect string) {
		w := httptest.NewRecorder()
		req := httptest.NewRequest("POST", route, strings.NewReader(body))
		req.Header.Set("Origin", "https://ql.example")
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-QuantLab-Control", "1")
		r.ServeHTTP(w, req)
		if w.Code != code || !strings.Contains(w.Body.String(), expect) || strings.Contains(w.Body.String(), "QLOPS_PRIVATE") {
			t.Errorf("unexpected response %d %s", w.Code, w.Body.String())
		}
	}
	check(401, "{}", "")
	actor = 7
	check(200, "{}", "sync /path")
	check(200, `{"keyword":"QLOPS_PRIVATE"}`, `"items":[]`)
	check(413, strings.Repeat("a", 17000), "")
	route = "/admin/observability/database"
	check(200, "{}", "thresholdMs")
	check(400, `{"sql":"QLOPS_PRIVATE"}`, "INVALID_QUERY")
	route = "/admin/observability/logs/search"
	srv.Close()
	check(502, "{}", "UPSTREAM")
	t.Setenv("QUANTLAB_OPS_VIEWER_IDS", "")
	check(403, "{}", "DENIED")
}
