package console

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"
)

func call(s http.Handler, actor, path, session, body string) *httptest.ResponseRecorder {
	r := httptest.NewRequest("POST", "/"+path, strings.NewReader(body))
	for k, v := range map[string]string{"X-Actor": actor, "Origin": "https://test.local", "X-Token-Id": strings.Repeat("f", 64), "X-Token-Expires": strconv.FormatInt(time.Now().Add(time.Hour).Unix(), 10), "X-Request-ID": "e093306c-2e3a-445f-80ed-e7c5ff1e59df", "Content-Type": "application/json"} {
		r.Header.Set(k, v)
	}
	if session != "" {
		r.Header.Set("X-SQL-Session", session)
	}
	w := httptest.NewRecorder()
	s.ServeHTTP(w, r)
	return w
}
func TestAccess(t *testing.T) {
	s := &Service{cfg: Config{Enabled: true, Origin: "https://test.local"}, targets: map[string]*target{"demo": {Target: Target{ID: "demo", Readers: []string{"2"}, Admins: []string{"1"}}}}, now: time.Now}
	for _, a := range []string{"1", "2", "3"} {
		w := call(s, a, "access", "", "{}")
		if w.Code != 200 || !strings.Contains(w.Body.String(), `"enabled":`+strconv.FormatBool(a != "3")) {
			t.Errorf("role %s wants independent access, got %d %s", a, w.Code, w.Body)
		}
	}
	for _, a := range []string{"1", "2"} {
		w := call(s, a, "preview", "none", `{"targetId":"demo","sql":"UPDATE notes SET note='x' WHERE id=1"}`)
		if w.Code != 403 {
			t.Errorf("default closed wanted 403 got %d", w.Code)
		}
	}
	if w := call(s, "2", "access", "", `{"actor":"1"}`); w.Code != 400 {
		t.Errorf("spoofed actor: %d", w.Code)
	}
	if _, err := Open(context.Background(), Config{}); err == nil {
		t.Fatal("empty config enabled")
	}
}
