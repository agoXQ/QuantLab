package main

import (
	mw "github.com/agoXQ/QuantLab/app/gateway/interfaces/middleware"
	"github.com/agoXQ/QuantLab/app/gateway/internal/svc"
	"github.com/agoXQ/QuantLab/app/user/infrastructure/token"
	"github.com/gin-gonic/gin"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestResetBoundary(t *testing.T) {
	resetConfig(t)
	jwt := token.MustNewJWTIssuer(token.Config{Secret: sqlSecret})
	route, _ := gatewayHTTP(&svc.ServiceContext{TokenVerifier: jwt})
	for _, tc := range []struct {
		name, path, origin string
		code               int
	}{
		{"lookup", "admin/password-reset/lookup", sqlSite, 401}, {"issue", "admin/password-reset/issue", sqlSite, 401}, {"revoke", "admin/password-reset/revoke", sqlSite, 401}, {"inspect", "password-reset/inspect", sqlSite, 410}, {"complete", "password-reset/complete", sqlSite, 410}, {"origin", "admin/password-reset/issue", "https://wrong.invalid", 403},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest("POST", "/api/v1/"+tc.path, strings.NewReader("{}"))
			req.Header.Set("Origin", tc.origin)
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("X-User-Id", "1")
			w := httptest.NewRecorder()
			route.ServeHTTP(w, req)
			if w.Code != tc.code || w.Header().Get("Cache-Control") != "no-store" || w.Header().Get("Access-Control-Allow-Origin") != "" {
				t.Errorf("want protected response %d, got %d", tc.code, w.Code)
			}
		})
	}
}
func TestResetSessionUnavailable(t *testing.T) {
	jwt := token.MustNewJWTIssuer(token.Config{Secret: sqlSecret})
	h, _ := gatewayHTTP(&svc.ServiceContext{TokenVerifier: jwt})
	r := httptest.NewRequest("GET", "/api/v1/users/42", nil)
	r.Header.Set("Authorization", "Bearer "+sqlToken(t, jwt, 42))
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 503 {
		t.Fatalf("expected unavailable session authority 503, got %d", w.Code)
	}
}

func TestResetSessionQueryBudget(t *testing.T) {
	j := token.MustNewJWTIssuer(token.Config{Secret: sqlSecret})
	calls := 0
	j.CheckSession = func(id, version int64) (bool, error) { calls++; return id == 42 && version == 0, nil }
	h := gin.New()
	h.Use(mw.Auth(j, false))
	h.GET("/read", func(c *gin.Context) { c.Status(200) })
	for _, auth := range []bool{false, true} {
		calls = 0
		want := 0
		r := httptest.NewRequest("GET", "/read", nil)
		if auth {
			want = 1
			r.Header.Set("Authorization", "Bearer "+sqlToken(t, j, 42))
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != 200 || calls != want {
			t.Fatalf("auth=%t status=%d checks=%d", auth, w.Code, calls)
		}
	}
}
