package handler

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	user "github.com/agoXQ/QuantLab/app/user/pb"
	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v4"
)

const browserCookie = "__Host-ql-browser"
const sessionCookie = "__Host-ql-grafana"

type digest = [32]byte
type grant struct {
	actor             int64
	browser           digest
	mode              string // empty for redeemed sessions
	until, credential time.Time
}
type nativeState struct {
	sync.Mutex
	entries map[digest]grant
	now     func() time.Time
}

func key(s string) digest { return sha256.Sum256([]byte(s)) }
func secret() string {
	var b [32]byte
	rand.Read(b[:])
	return base64.RawURLEncoding.EncodeToString(b[:])
}
func cookie(w http.ResponseWriter, name, value string) {
	http.SetCookie(w, &http.Cookie{Name: name, Value: value, Secure: true, HttpOnly: true, SameSite: http.SameSiteStrictMode, Path: "/"})
}
func trustedOrigin(r *http.Request) bool {
	origin := os.Getenv("QUANTLAB_OPS_ORIGIN")
	return strings.HasPrefix(origin, "https://") && len(r.Header.Values("Origin")) == 1 && r.Header.Get("Origin") == origin
}
func (h *Handler) nativePermission(ctx context.Context, id int64) int {
	if os.Getenv("QUANTLAB_GRAFANA_ENABLED") != "true" || !strings.HasPrefix(os.Getenv("QUANTLAB_OPS_ORIGIN"), "https://") || !opsViewer(id) || !listed("QUANTLAB_GRAFANA_EDITOR_IDS", id) {
		return 403
	}
	if h.svc.User == nil {
		return 503
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	u, err := h.svc.User.GetUser(ctx, &user.GetUserRequest{UserId: id})
	if err != nil {
		return 503
	}
	if u.GetUser().GetId() != id || u.GetUser().GetStatus() != 1 {
		return 403
	}
	return 0
}

// Called under lock. Browser logout removes pending tickets as well as sessions.
func (s *nativeState) sweep(browser digest, actor int64, mode string) int {
	count := 0
	now := s.now()
	for k, g := range s.entries {
		if !now.Before(g.until) || g.browser == browser && (g.actor != actor || mode != "" && mode == g.mode) {
			delete(s.entries, k)
		} else if g.actor == actor {
			count++
		}
	}
	return count
}
func (h *Handler) registerNative(r *gin.RouterGroup) {
	g := r.Group("/admin/grafana")
	serve := func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		fail := func(code int) {
			c.JSON(code, gin.H{"code": code, "message": "Grafana 暂不可用", "reason": "GRAFANA_UNAVAILABLE"})
		}
		post := c.Request.Method == "POST"
		if post && (!trustedOrigin(c.Request) || c.GetHeader("X-QuantLab-Control") != "1" || c.ContentType() != "application/json") {
			fail(403)
			return
		}
		s := &h.native
		browser, _ := c.Cookie(browserCookie)
		if strings.HasSuffix(c.FullPath(), "/revoke") {
			s.Lock()
			s.sweep(key(browser), 0, "")
			s.Unlock()
			c.Status(204)
			return
		}
		actor, ok := requireLogin(c)
		if !ok {
			return
		}
		code := h.nativePermission(c.Request.Context(), actor)
		if browser != "" {
			s.Lock()
			s.sweep(key(browser), actor, "")
			s.Unlock()
		}
		if code == 503 {
			fail(code)
			return
		}
		if !post {
			if code == 0 && browser == "" {
				cookie(c.Writer, browserCookie, secret())
			}
			c.JSON(200, gin.H{"code": 0, "data": gin.H{"enabled": code == 0}})
			return
		}
		if code != 0 {
			fail(code)
			return
		}
		var body struct {
			Mode string `json:"mode"`
		}
		dec := json.NewDecoder(http.MaxBytesReader(c.Writer, c.Request.Body, 256))
		dec.DisallowUnknownFields()
		if dec.Decode(&body) != nil || dec.Decode(new(any)) != io.EOF || body.Mode != "embed" && body.Mode != "window" {
			fail(400)
			return
		}
		// Auth middleware has verified this exact bearer. Read only its expiry.
		var claims jwt.RegisteredClaims
		auth := strings.Fields(c.GetHeader("Authorization"))
		if len(auth) != 2 {
			fail(401)
			return
		}
		if _, _, err := jwt.NewParser().ParseUnverified(auth[1], &claims); err != nil || claims.ExpiresAt == nil || !claims.ExpiresAt.After(s.now()) {
			fail(401)
			return
		}
		if browser == "" {
			browser = secret()
			cookie(c.Writer, browserCookie, browser)
		}
		ticket := secret()
		expiry := s.now().Add(30 * time.Second)
		if claims.ExpiresAt.Before(expiry) {
			expiry = claims.ExpiresAt.Time
		}
		s.Lock()
		if s.sweep(key(browser), actor, body.Mode) >= 32 || len(s.entries) >= 4096 {
			s.Unlock()
			fail(429)
			return
		}
		s.entries[key(ticket)] = grant{actor, key(browser), body.Mode, expiry, claims.ExpiresAt.Time}
		s.Unlock()
		c.JSON(200, gin.H{"code": 0, "data": gin.H{"ticket": ticket, "expiresAt": expiry}})
	}
	g.GET("/access", serve)
	g.POST("/tickets", serve)
	g.POST("/sessions/revoke", serve)
}

// GrafanaGuard is only mounted on the private loopback listener.
func (h *Handler) GrafanaGuard() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		exchange := r.URL.Path == "/exchange" && r.Method == "POST"
		var value string
		invalid := 401
		if exchange {
			if !trustedOrigin(r) {
				w.WriteHeader(403)
				return
			}
			r.Body = http.MaxBytesReader(w, r.Body, 256)
			if r.URL.RawQuery != "" || r.ParseForm() != nil || len(r.PostForm) != 1 || len(r.PostForm["ticket"]) != 1 {
				w.WriteHeader(400)
				return
			}
			value = r.PostForm.Get("ticket")
			invalid = 410
		} else if r.URL.Path == "/verify" && r.Method == "GET" {
			if c, err := r.Cookie(sessionCookie); err == nil {
				value = c.Value
			}
		} else {
			w.WriteHeader(404)
			return
		}
		s := &h.native
		k := key(value)
		s.Lock()
		g, ok := s.entries[k]
		s.Unlock()
		if !ok || exchange != (g.mode != "") || !s.now().Before(g.until) {
			w.WriteHeader(invalid)
			return
		}
		code := h.nativePermission(r.Context(), g.actor)
		// Recheck after RPC: a competing exchange or logout may have won.
		s.Lock()
		defer s.Unlock()
		current, ok := s.entries[k]
		if !ok || !s.now().Before(current.until) {
			w.WriteHeader(invalid)
			return
		}
		if code != 0 {
			delete(s.entries, k)
			w.WriteHeader(code)
			return
		}
		g.until = s.now().Add(15 * time.Minute)
		if g.credential.Before(g.until) {
			g.until = g.credential
		}
		if exchange {
			delete(s.entries, k)
			g.mode = ""
			token := secret()
			s.entries[key(token)] = g
			cookie(w, sessionCookie, token)
			w.Header().Set("Location", "/d/quantlab-logs")
			w.WriteHeader(303)
			return
		}
		s.entries[k] = g
		w.Header().Set("X-QL-User", "ql-ops-"+strconv.FormatInt(g.actor, 10))
		w.WriteHeader(204)
	})
}
