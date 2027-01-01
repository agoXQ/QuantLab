package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"io"
	"log"
	"mime"
	"net"
	"net/http"
	"net/url"
	"os"
	"path"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"google.golang.org/grpc/metadata"

	"github.com/agoXQ/QuantLab/app/gateway/internal/svc"
	"github.com/agoXQ/QuantLab/app/user/infrastructure/token"
	user "github.com/agoXQ/QuantLab/app/user/pb"
)

const (
	sqlBase       = "/api/v1/admin/sql"
	sqlBodyLimit  = 128 << 10
	sqlReplyLimit = 2 << 20
)

type sqlGateway struct {
	svc       *svc.ServiceContext
	origin    string
	enabled   bool
	transport *http.Transport
}

// Keep this outside Gin. Generic request logging, CORS, redirects and panic
// recovery must not see SQL, external correlation IDs or session secrets.
func newSQLGateway(sc *svc.ServiceContext, next http.Handler) http.Handler {
	origin := os.Getenv("QUANTLAB_SQL_ORIGIN")
	socket := os.Getenv("QUANTLAB_SQL_SOCKET")
	if socket == "" {
		socket = "/run/quantlab-sql/console.sock"
	}
	g := &sqlGateway{
		svc: sc, origin: origin,
		enabled: os.Getenv("QUANTLAB_SQL_ENABLED") == "true" && validSQLOrigin(origin) && path.IsAbs(socket) && path.Clean(socket) == socket,
		transport: &http.Transport{
			DisableKeepAlives: true, DisableCompression: true, MaxResponseHeaderBytes: 8192,
			DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
				return (&net.Dialer{}).DialContext(ctx, "unix", socket)
			},
		},
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, sqlBase) || strings.HasPrefix(path.Clean(r.URL.Path), sqlBase) {
			g.serve(w, r)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func validSQLOrigin(origin string) bool {
	u, err := url.Parse(origin)
	if err != nil || u.Hostname() == "" || origin != u.Scheme+"://"+u.Host {
		return false
	}
	return u.Scheme == "https" || (u.Scheme == "http" && net.ParseIP(u.Hostname()).IsLoopback())
}

func sqlRoute(p string) string {
	op := strings.TrimPrefix(p, sqlBase+"/")
	switch op {
	case "access", "open", "catalog", "query", "preview", "confirm", "cancel", "status", "history", "revoke":
		if p == sqlBase+"/"+op {
			return op
		}
	}
	return ""
}

func only(h http.Header, name string) string {
	if vals := h.Values(name); len(vals) == 1 {
		return vals[0]
	}
	return ""
}

func sqlHeadersOK(r *http.Request, origin, op string) bool {
	m, params, err := mime.ParseMediaType(only(r.Header, "Content-Type"))
	if err != nil || m != "application/json" || (len(params) > 0 && (len(params) != 1 || !strings.EqualFold(params["charset"], "utf-8"))) {
		return false
	}
	if only(r.Header, "Origin") != origin || origin == "" || only(r.Header, "X-QuantLab-Control") != "1" || len(r.Header.Values("Content-Encoding")) > 0 {
		return false
	}
	if op == "access" || op == "open" {
		return len(r.Header.Values("X-SQL-Session")) == 0
	}
	raw := only(r.Header, "X-SQL-Session")
	v, err := base64.RawURLEncoding.Strict().DecodeString(raw)
	return err == nil && len(raw) == 43 && len(v) == 32
}

func (g *sqlGateway) active(ctx context.Context, actor int64) (int, string) {
	if g.svc.User == nil {
		return 503, "AUTH_UNAVAILABLE"
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	ctx = metadata.NewOutgoingContext(ctx, metadata.Pairs("x-user-id", strconv.FormatInt(actor, 10)))
	u, err := g.svc.User.GetUser(ctx, &user.GetUserRequest{UserId: actor})
	if err != nil {
		return 503, "AUTH_UNAVAILABLE"
	}
	if u.GetUser().GetId() != actor || u.GetUser().GetStatus() != 1 {
		return 403, "DENIED"
	}
	return 0, ""
}

func (g *sqlGateway) serve(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	requestID := uuid.NewString()
	op := sqlRoute(r.URL.Path)
	var actor int64
	var status int
	w.Header().Set("X-Request-Id", requestID)
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	fail := func(code int, reason string) {
		status = code
		w.WriteHeader(code)
		_ = json.NewEncoder(w).Encode(map[string]any{"code": code, "request_id": requestID, "reason": reason, "message": sqlMessages[reason]})
	}
	defer func() {
		if recover() != nil && status == 0 {
			fail(503, "AUTH_UNAVAILABLE")
		}
		// Only denial events for a verified identity need a user ID.
		if status >= 400 && actor > 0 {
			log.Printf("[sql-console] request_id=%s actor=%d action=%s status=%d elapsed=%s", requestID, actor, op, status, time.Since(start))
			return
		}
		log.Printf("[sql-console] request_id=%s action=%s status=%d elapsed=%s", requestID, op, status, time.Since(start))
	}()
	if op == "" || r.Method != "POST" || r.RequestURI != r.URL.Path || r.URL.RawPath != "" || r.URL.RawQuery != "" || r.URL.ForceQuery {
		fail(403, "DENIED")
		return
	}
	if !g.enabled {
		if op == "access" {
			status = 200
			_ = json.NewEncoder(w).Encode(map[string]any{"code": 0, "request_id": requestID, "data": map[string]bool{"enabled": false}})
		} else {
			fail(403, "DENIED")
		}
		return
	}
	if !sqlHeadersOK(r, g.origin, op) {
		fail(403, "DENIED")
		return
	}
	header := only(r.Header, "Authorization")
	scheme, raw, ok := strings.Cut(header, " ")
	if !ok || !strings.EqualFold(scheme, "Bearer") || raw == "" || g.svc.TokenVerifier == nil {
		fail(401, "LOGIN_REQUIRED")
		return
	}
	identity, err := g.svc.TokenVerifier.VerifyAccessIdentity(raw)
	if err == token.ErrSessionUnavailable {
		fail(503, "AUTH_UNAVAILABLE")
		return
	}
	if err != nil {
		fail(401, "LOGIN_REQUIRED")
		return
	}
	actor = identity.UserID
	ctx, cancel := context.WithDeadline(r.Context(), start.Add(6*time.Second))
	defer cancel()
	// Also bound reads from slow clients. A context deadline alone does not
	// interrupt net/http's Read on the incoming body.
	_ = http.NewResponseController(w).SetReadDeadline(start.Add(6 * time.Second))
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, sqlBodyLimit))
	if err != nil {
		fail(413, "TOO_LARGE")
		return
	}
	if !utf8.Valid(body) || !json.Valid(body) || bytes.TrimSpace(body)[0] != '{' {
		fail(400, "INVALID_SQL")
		return
	}
	if code, reason := g.active(ctx, actor); code != 0 {
		fail(code, reason)
		return
	}
	if !time.Now().Before(identity.ExpiresAt) {
		fail(401, "LOGIN_REQUIRED")
		return
	}
	data, code, reason := g.forward(ctx, op, requestID, identity, only(r.Header, "X-SQL-Session"), body)
	if reason != "" {
		fail(code, reason)
		return
	}
	status = code
	w.WriteHeader(code)
	_, _ = w.Write(data)
}

// Only the executor validates the operation-specific JSON schema. Preserve
// bytes for duplicate-key rejection and the exact preflight-to-confirm binding.
func (g *sqlGateway) forward(ctx context.Context, op, id string, who token.AccessIdentity, session string, body []byte) ([]byte, int, string) {
	req, err := http.NewRequestWithContext(ctx, "POST", "http://sql-console/"+op, bytes.NewReader(body))
	if err != nil {
		return nil, 503, "TARGET_UNAVAILABLE"
	}
	sum := sha256.Sum256([]byte(who.TokenID))
	req.Header.Set("X-Token-Id", hex.EncodeToString(sum[:]))
	req.Header.Set("X-Token-Expires", strconv.FormatInt(who.ExpiresAt.Unix(), 10))
	req.Header.Set("X-Actor", strconv.FormatInt(who.UserID, 10))
	req.Header.Set("X-Request-Id", id)
	req.Header.Set("Origin", g.origin)
	req.Header.Set("Content-Type", "application/json")
	if session != "" {
		req.Header.Set("X-SQL-Session", session)
	}
	// A single RoundTrip. No redirect, automatic retry, client-provided
	// idempotency key, or untrusted response headers.
	resp, err := g.transport.RoundTrip(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, 504, "TIMEOUT"
		}
		return nil, 503, "TARGET_UNAVAILABLE"
	}
	defer resp.Body.Close()
	typ, _, err := mime.ParseMediaType(only(resp.Header, "Content-Type"))
	if err != nil || typ != "application/json" || resp.ContentLength > sqlReplyLimit {
		return nil, 503, "TARGET_UNAVAILABLE"
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, sqlReplyLimit+1))
	var env struct {
		Code   *int   `json:"code"`
		Reason string `json:"reason"`
	}
	if err != nil || len(data) > sqlReplyLimit || !utf8.Valid(data) || json.Unmarshal(data, &env) != nil || env.Code == nil {
		return nil, 503, "TARGET_UNAVAILABLE"
	}
	if (resp.StatusCode == 200 || resp.StatusCode == 202) && *env.Code == 0 {
		return data, resp.StatusCode, ""
	}
	if *env.Code == resp.StatusCode && resp.StatusCode >= 400 && resp.StatusCode < 600 && sqlMessages[env.Reason] != "" {
		return nil, resp.StatusCode, env.Reason
	}
	return nil, 503, "TARGET_UNAVAILABLE"
}

var sqlMessages = map[string]string{
	"LOGIN_REQUIRED": "请重新登录", "DENIED": "无权执行该操作", "AUTH_UNAVAILABLE": "暂时无法核验身份",
	"INVALID_SQL": "请检查输入和 SQL 语法", "UNSUPPORTED": "不支持此语句", "TOO_LARGE": "请求或结果过大，请缩小范围",
	"WRITE_LIMIT": "写入超过 100 行，请缩小范围", "UNSAFE_WRITE": "无法安全核对写入范围",
	"PREVIEW_STALE": "数据已变化，请重新预览", "EXPIRED": "预览已失效，请重新预览", "CONSTRAINT": "数据约束冲突，请核对后重试",
	"BUSY": "目标正在处理中，请稍后核实", "CAPACITY": "系统繁忙，请稍后重试",
	"TARGET_UNAVAILABLE": "目标暂不可用", "AUDIT_UNAVAILABLE": "操作记录暂不可用", "TIMEOUT": "操作超时，请核实结果",
}
