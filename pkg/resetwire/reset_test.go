package resetwire

import (
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func TestPolicyDrift(t *testing.T) {
	f := t.TempDir() + "/policy"
	t.Setenv("QUANTLAB_RESET_POLICY_FILE", f)
	t.Setenv("QUANTLAB_RESET_ORIGIN", "https://reset.example.org")
	t.Setenv("QUANTLAB_RESET_SOCKET", "/tmp/test.sock")
	if e := os.WriteFile(f, []byte(`{"version":1,"protected_ids":[1,2,3],"sources_digest":"`+strings.Repeat("a", 64)+`"}`), 0600); e != nil {
		t.Fatal(e)
	}
	t.Setenv("MCP_QUOTA_ADMIN_ID", "2")
	t.Setenv("QUANTLAB_GRAFANA_EDITOR_IDS", "3")
	t.Setenv("QUANTLAB_OPS_VIEWER_IDS", "1,2,3")
	if _, e := Load(); e != nil {
		t.Fatal(e)
	}
	for _, key := range []string{"MCP_QUOTA_ADMIN_ID", "QUANTLAB_GRAFANA_EDITOR_IDS", "QUANTLAB_OPS_VIEWER_IDS"} {
		t.Run(key, func(t *testing.T) {
			t.Setenv(key, "90")
			if _, e := Load(); e == nil {
				t.Error("admin missing from protected IDs accepted")
			}
		})
	}
}
func TestMalformedBody(t *testing.T) {
	for _, body := range []string{`{"email":null}`, `{"email":"ok","Email":"bad"}`, `{"email":"x","email":"y"}`, `{"email":"x"}true`} {
		r := httptest.NewRequest("POST", "/", strings.NewReader(body))
		if _, ok := Read(r, "lookup"); ok {
			t.Error("invalid fields accepted")
		}
	}
}
