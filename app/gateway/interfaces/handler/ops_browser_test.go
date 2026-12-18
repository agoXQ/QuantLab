//go:build integration

package handler

import (
	"github.com/agoXQ/QuantLab/app/gateway/internal/svc"
	"github.com/agoXQ/QuantLab/app/ops"
	"github.com/gin-gonic/gin"
	"log"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"testing"
)

func TestOpsBrowser(t *testing.T) {
	dir, e := os.MkdirTemp("/tmp", "ops-")
	if e != nil {
		t.Fatal(e)
	}
	defer os.Remove(dir)
	path := dir + "/q"
	t.Setenv("QUANTLAB_OPS_SOCKET", path)
	t.Setenv("QUANTLAB_OPS_ORIGIN", "https://test.invalid")
	t.Setenv("QUANTLAB_OPS_VIEWER_IDS", "7")
	ln, e := net.Listen("unix", path)
	if e != nil {
		t.Fatal(e)
	}
	for _, k := range []string{"TEST_LOKI", "TEST_PROM"} {
		if !strings.HasPrefix(os.Getenv(k), "http://127.0.0.1:") {
			t.Fatal("isolated endpoints required")
		}
	}
	srv := &http.Server{Handler: ops.New(os.Getenv("TEST_LOKI"), os.Getenv("TEST_PROM"))}
	go srv.Serve(ln)
	defer srv.Close()
	var audit strings.Builder
	prior := log.Writer()
	log.SetOutput(&audit)
	defer log.SetOutput(prior)
	r := gin.New()
	r.Use(func(c *gin.Context) { c.Set("gateway_caller_id", int64(7)) })
	h := NewHandler(&svc.ServiceContext{User: &mockQuotaUser{active: 1}})
	g := r.Group("/api/v1")
	h.registerOps(g)
	h.mountQuota(g, nil, "")
	api := httptest.NewServer(r)
	defer api.Close()
	cmd := exec.Command("node", "scripts/ops.integration.mjs")
	cmd.Dir = os.Getenv("OPS_FE")
	cmd.Env = append(os.Environ(), "OPS_TEST_API="+api.URL)
	out, err := cmd.CombinedOutput()
	api.Close()
	if err != nil {
		t.Fatalf("%s %s", out, err)
	}
	if strings.Contains(audit.String(), "QL_TEST_PRIVATE") {
		t.Fatal("keyword leaked")
	}
	t.Log(string(out))
}
