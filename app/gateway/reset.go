package main

import (
	"bytes"
	"context"
	"github.com/agoXQ/QuantLab/app/gateway/internal/svc"
	"github.com/agoXQ/QuantLab/app/user/infrastructure/token"
	wire "github.com/agoXQ/QuantLab/pkg/resetwire"
	"github.com/google/uuid"
	"io"
	"log"
	"math"
	"mime"
	"net"
	"net/http"
	"os"
	"path"
	"strings"
	"sync"
	"time"
)

type resetLimiter struct {
	mu   sync.Mutex
	seen map[string][]time.Time
}

func (l *resetLimiter) retryAfter(key string, now time.Time) int {
	l.mu.Lock()
	defer l.mu.Unlock()

	since := now.Add(-time.Minute)
	stamps := l.seen[key]
	for len(stamps) > 0 && !stamps[0].After(since) {
		stamps = stamps[1:]
	}
	if len(stamps) >= 30 {
		return int(math.Ceil(stamps[0].Sub(since).Seconds()))
	}
	if len(l.seen) >= 4096 && len(stamps) == 0 {
		for k, v := range l.seen {
			if v[len(v)-1].Before(since) {
				delete(l.seen, k)
			}
		}
		if len(l.seen) >= 4096 {
			return 60
		}
	}
	l.seen[key] = append(stamps, now)
	return 0
}
func newResetGateway(sc *svc.ServiceContext, next http.Handler) http.Handler {
	cfg, e := wire.Load()
	enabled := e == nil && os.Getenv("QUANTLAB_RESET_ENABLED") == "true"
	tr := &http.Transport{DisableKeepAlives: true, DisableCompression: true, DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "unix", cfg.Socket)
	}}
	l := resetLimiter{seen: map[string][]time.Time{}}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := path.Clean(r.URL.Path)
		if !strings.HasPrefix(p, strings.TrimSuffix(wire.Admin, "/")) && !strings.HasPrefix(p, strings.TrimSuffix(wire.Public, "/")) {
			next.ServeHTTP(w, r)
			return
		}
		id := uuid.NewString()
		op, ok := wire.Operation(r.URL.Path)
		retry := 0
		fail := func(code int, reason string) {
			if log.Output(2, "[password-reset] request="+id+" action="+op+" result="+reason) != nil {
				code = 503
				reason = "UNAVAILABLE"
			}
			n := 0
			if code == 429 {
				n = retry
			}
			wire.Reply(w, id, code, reason, nil, n)
		}
		defer func() {
			if recover() != nil {
				fail(503, "RESULT_UNKNOWN")
			}
		}()
		if !enabled {
			fail(503, "UNAVAILABLE")
			return
		}
		typ, _, _ := mime.ParseMediaType(only(r.Header, "Content-Type"))
		if !ok || r.URL.ForceQuery || r.URL.RawQuery != "" || r.URL.RawPath != "" || r.Method != "POST" || only(r.Header, "Origin") != cfg.Origin || typ != "application/json" || len(r.Header.Values("Authorization")) > 1 {
			fail(403, "DENIED")
			return
		}
		auth := r.Header.Get("Authorization")
		if strings.HasPrefix(p, wire.Admin) {
			if sc.TokenVerifier == nil || !strings.HasPrefix(auth, "Bearer ") {
				fail(401, "LOGIN_REQUIRED")
				return
			}
			who, e := sc.TokenVerifier.VerifyAccessIdentity(strings.TrimPrefix(auth, "Bearer "))
			if e == token.ErrSessionUnavailable {
				fail(503, "UNAVAILABLE")
				return
			}
			if e != nil {
				fail(401, "LOGIN_REQUIRED")
				return
			}
			if who.UserID != 1 && op != "access" {
				fail(403, "DENIED")
				return
			}
			if op == "lookup" {
				retry = l.retryAfter("lookup", time.Now())
			}
			if retry > 0 {
				fail(429, "RATE_LIMITED")
				return
			}
		} else {
			host, _, _ := net.SplitHostPort(r.RemoteAddr)
			if ip := net.ParseIP(host); ip != nil && ip.IsLoopback() {
				if forwarded := net.ParseIP(only(r.Header, "X-Real-IP")); forwarded != nil {
					host = forwarded.String()
				}
			}
			if retry = l.retryAfter("public:"+host, time.Now()); retry > 0 {
				fail(429, "RATE_LIMITED")
				return
			}
		}
		b, ok := wire.Read(r, op)
		if !ok {
			if strings.HasPrefix(p, wire.Public) {
				fail(410, "LINK_INVALID")
			} else {
				fail(400, "INVALID_INPUT")
			}
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 9*time.Second)
		defer cancel()
		req, _ := http.NewRequestWithContext(ctx, "POST", "http://user"+p, bytes.NewReader(b))
		req.Header.Set("X-Request-Id", id)
		req.Header.Set("X-Policy", cfg.Digest)
		req.Header.Set("Authorization", auth)
		res, e := tr.RoundTrip(req)
		if e != nil {
			fail(503, "RESULT_UNKNOWN")
			return
		}
		defer res.Body.Close()
		body, e := io.ReadAll(io.LimitReader(res.Body, 16385))
		if e != nil || len(body) > 16384 || res.Header.Get("X-Request-Id") != id {
			fail(503, "RESULT_UNKNOWN")
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Request-Id", id)
		w.WriteHeader(res.StatusCode)
		_, _ = w.Write(body)
	})
}
