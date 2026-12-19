//go:build grafana_stack

package handler

import (
	"github.com/gin-gonic/gin"
	"net/http"
	"os"
	"testing"
)

// Disposable loopback fixture in the test proxy's network namespace only.
func TestNativeStack(t *testing.T) {
	if os.Getenv("QL_DISPOSABLE") != "yes" {
		t.Skip()
	}
	h, r, b, _ := nativeFixture(t)
	t.Setenv("QUANTLAB_OPS_ORIGIN", os.Getenv("TEST_ORIGIN"))
	r.GET("/fixture", func(c *gin.Context) {
		// Simulate an operator changing the disposable allowlists while
		// keeping the browser identity and its signed credential unchanged.
		switch c.Query("role") {
		case "ordinary":
			os.Setenv("QUANTLAB_OPS_VIEWER_IDS", "")
			os.Setenv("QUANTLAB_GRAFANA_EDITOR_IDS", "")
		case "viewer":
			os.Setenv("QUANTLAB_OPS_VIEWER_IDS", "7")
			os.Setenv("QUANTLAB_GRAFANA_EDITOR_IDS", "")
		case "editor":
			os.Setenv("QUANTLAB_OPS_VIEWER_IDS", "7")
			os.Setenv("QUANTLAB_GRAFANA_EDITOR_IDS", "7")
		}
		c.String(200, b)
	})
	go http.ListenAndServe("127.0.0.1:18081", h.GrafanaGuard())
	t.Fatal(http.ListenAndServe("127.0.0.1:18082", r))
}
