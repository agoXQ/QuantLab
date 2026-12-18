package handler

import (
	"encoding/json"
	"github.com/agoXQ/QuantLab/app/gateway/interfaces/middleware"
	"github.com/agoXQ/QuantLab/app/gateway/internal/svc"
	"github.com/agoXQ/QuantLab/app/user/infrastructure/token"
	"github.com/gin-gonic/gin"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

const testOrigin = "https://quantlab.test"

func nativeFixture(t *testing.T) (*Handler, *gin.Engine, string, *mockQuotaUser) {
	t.Helper()
	t.Setenv("QUANTLAB_GRAFANA_ENABLED", "true")
	t.Setenv("QUANTLAB_GRAFANA_EDITOR_IDS", "7")
	t.Setenv("QUANTLAB_OPS_VIEWER_IDS", "7")
	t.Setenv("QUANTLAB_OPS_ORIGIN", testOrigin)
	v := token.MustNewJWTIssuer(token.Config{Secret: strings.Repeat("x", 40), AccessTTL: time.Hour})
	pair, e := v.Issue(7)
	if e != nil {
		t.Fatal(e)
	}
	u := &mockQuotaUser{active: 1}
	h := NewHandler(&svc.ServiceContext{User: u, TokenVerifier: v})
	r := gin.New()
	r.Use(middleware.Auth(v, false))
	h.RegisterAll(r.Group("/api/v1"))
	return h, r, pair.AccessToken, u
}
func nativeCall(h http.Handler, path, bearer, origin string, cookie *http.Cookie) *httptest.ResponseRecorder {
	method := "POST"
	if path == "access" {
		method = "GET"
	}
	r := httptest.NewRequest(method, "/api/v1/admin/grafana/"+path, strings.NewReader(`{"mode":"embed"}`))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Authorization", "Bearer "+bearer)
	r.Header.Set("Origin", origin)
	r.Header.Set("X-QuantLab-Control", "1")
	if cookie != nil {
		r.AddCookie(cookie)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}
func TestGrafanaPermissions(t *testing.T) {
	_, r, b, u := nativeFixture(t)
	if nativeCall(r, "access", "", "", nil).Code != 401 {
		t.Fatal("missing anonymous rejection")
	}
	if nativeCall(r, "tickets", b, "https://wrong.test", nil).Code != 403 {
		t.Fatal("origin")
	}
	if nativeCall(r, "exchange", b, testOrigin, nil).Code != 404 {
		t.Fatal("public exchange")
	}
	for _, key := range []string{"QUANTLAB_OPS_VIEWER_IDS", "QUANTLAB_GRAFANA_EDITOR_IDS", "QUANTLAB_GRAFANA_ENABLED"} {
		t.Run(key, func(t *testing.T) {
			t.Setenv(key, "")
			if nativeCall(r, "tickets", b, testOrigin, nil).Code != 403 {
				t.Fatal("unauthorized")
			}
		})
	}
	u.active = 0
	if nativeCall(r, "tickets", b, testOrigin, nil).Code != 403 {
		t.Fatal("inactive")
	}
}
func TestGrafanaSingleUse(t *testing.T) {
	h, r, b, _ := nativeFixture(t)
	w := nativeCall(r, "tickets", b, testOrigin, nil)
	var result struct{ Data struct{ Ticket string } }
	json.Unmarshal(w.Body.Bytes(), &result)
	if w.Code != 200 || result.Data.Ticket == "" {
		t.Fatalf("expected a ticket, got %d", w.Code)
	}
	browser := w.Result().Cookies()[0]
	guard := h.GrafanaGuard()
	exchange := func() *httptest.ResponseRecorder {
		req := httptest.NewRequest("POST", "/exchange", strings.NewReader(url.Values{"ticket": {result.Data.Ticket}}.Encode()))
		req.Header.Set("Origin", testOrigin)
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		reply := httptest.NewRecorder()
		guard.ServeHTTP(reply, req)
		return reply
	}
	replies := make(chan *httptest.ResponseRecorder, 8)
	for range 8 {
		go func() { replies <- exchange() }()
	}
	var session *http.Cookie
	for range 8 {
		got := <-replies
		if got.Code == 303 && session == nil {
			session = got.Result().Cookies()[0]
		} else if got.Code != 410 {
			t.Fatal(got.Code)
		}
	}
	if session == nil || !session.HttpOnly || !session.Secure || session.Domain != "" {
		t.Fatal("private cookie missing")
	}
	check := func(guard http.Handler, want int) {
		req := httptest.NewRequest("GET", "/verify", nil)
		req.AddCookie(session)
		req.Header.Set("X-WEBAUTH-USER", "admin")
		got := httptest.NewRecorder()
		guard.ServeHTTP(got, req)
		if got.Code != want || want == 204 && got.Header().Get("X-QL-User") != "ql-ops-7" {
			t.Fatalf("%v want %d", got.Result(), want)
		}
	}
	check(guard, 204)
	check(NewHandler(h.svc).GrafanaGuard(), 401)
	if nativeCall(r, "sessions/revoke", b, testOrigin, browser).Code != 204 {
		t.Fatal("logout")
	}
	check(guard, 401)
}

func TestGrafanaExpiryAndCapacity(t *testing.T) {
	h, r, b, _ := nativeFixture(t)
	now := time.Now()
	s := &h.native
	s.now = func() time.Time { return now }
	w := nativeCall(r, "tickets", b, testOrigin, nil)
	browser := w.Result().Cookies()[0]
	var first struct{ Data struct{ Ticket string } }
	json.Unmarshal(w.Body.Bytes(), &first)
	nativeCall(r, "tickets", b, testOrigin, browser)
	if _, ok := s.entries[key(first.Data.Ticket)]; ok || len(s.entries) != 1 {
		t.Fatal("same mode replacement")
	}
	now = now.Add(30 * time.Second)
	s.sweep(key(browser.Value), 7, "")
	if len(s.entries) != 0 {
		t.Fatal("ticket not expired")
	}
	for i := 0; i < 32; i++ {
		if nativeCall(r, "tickets", b, testOrigin, nil).Code != 200 {
			t.Fatal("early limit")
		}
	}
	if nativeCall(r, "tickets", b, testOrigin, nil).Code != 429 {
		t.Fatal("missing limit")
	}
	s.entries[key("old")] = grant{actor: 8, browser: key(browser.Value), until: now.Add(time.Minute)}
	nativeCall(r, "access", b, testOrigin, browser)
	if _, ok := s.entries[key("old")]; ok {
		t.Fatal("prior actor retained")
	}
}

func TestGrafanaSessionBounds(t *testing.T) {
	h, _, _, u := nativeFixture(t)
	now := time.Now()
	s := &h.native
	s.now = func() time.Time { return now }
	guard := h.GrafanaGuard()
	verify := func(want int) {
		r := httptest.NewRequest("GET", "/verify", nil)
		r.AddCookie(&http.Cookie{Name: sessionCookie, Value: "session"})
		w := httptest.NewRecorder()
		guard.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("got %d want %d", w.Code, want)
		}
	}
	for _, duration := range []time.Duration{time.Minute, time.Hour} {
		s.entries[key("session")] = grant{actor: 7, until: now.Add(time.Minute), credential: now.Add(duration)}
		verify(204)
		now = now.Add(min(15*time.Minute, duration))
		verify(401)
	}
	s.entries[key("session")] = grant{actor: 7, until: now.Add(time.Minute), credential: now.Add(time.Hour)}
	u.active = 0
	verify(403)
	u.active = 1
	verify(401)
}
