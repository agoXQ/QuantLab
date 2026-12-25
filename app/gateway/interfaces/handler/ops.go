package handler

import (
	"bytes"
	"context"
	"github.com/agoXQ/QuantLab/app/gateway/interfaces/middleware"
	user "github.com/agoXQ/QuantLab/app/user/pb"
	"github.com/gin-gonic/gin"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
)

func opsViewer(id int64) bool {
	return listed("QUANTLAB_OPS_VIEWER_IDS", id)
}
func listed(key string, id int64) bool {
	match := false
	for _, s := range strings.Split(os.Getenv(key), ",") {
		v, e := strconv.ParseInt(strings.TrimSpace(s), 10, 64)
		if e != nil || v <= 0 {
			return false
		}
		match = match || v == id
	}
	return match
}
func (h *Handler) registerOps(r *gin.RouterGroup) {
	origin := os.Getenv("QUANTLAB_OPS_ORIGIN")
	if origin == "" {
		origin = os.Getenv("MCP_PUBLIC_ORIGIN")
	}
	socket := os.Getenv("QUANTLAB_OPS_SOCKET")
	if socket == "" {
		socket = "/run/quantlab-ops/query.sock"
	}
	client := http.Client{Transport: &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "unix", socket)
	}}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	g := r.Group("/admin/observability")
	serve := func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		actor, ok := requireLogin(c)
		if !ok {
			return
		}
		start := time.Now()
		defer func() {
			slog.Info("ops read", "actor", actor, "action", c.FullPath(), "status", c.Writer.Status(), "elapsed", time.Since(start))
		}()
		fail := func(code int, reason string) {
			c.JSON(code, gin.H{"code": code, "reason": reason, "message": "运维查询不可用"})
		}
		ctx, cancel := context.WithTimeout(middleware.Outgoing(c), 6*time.Second)
		defer cancel()
		enabled := origin != "" && opsViewer(actor)
		if enabled {
			if h.svc.User == nil {
				fail(503, "AUTH_UNAVAILABLE")
				return
			}
			u, err := h.svc.User.GetUser(ctx, &user.GetUserRequest{UserId: actor})
			if err != nil {
				fail(503, "AUTH_UNAVAILABLE")
				return
			}
			enabled = u.GetUser().GetId() == actor && u.GetUser().GetStatus() == 1
		}
		if c.Request.Method == "GET" {
			c.JSON(200, gin.H{"code": 0, "data": gin.H{"enabled": enabled}})
			return
		}
		if !enabled || len(c.Request.Header.Values("Origin")) != 1 || c.GetHeader("Origin") != origin || c.GetHeader("X-QuantLab-Control") != "1" || c.ContentType() != "application/json" {
			fail(403, "DENIED")
			return
		}
		body, e := io.ReadAll(http.MaxBytesReader(c.Writer, c.Request.Body, 16384))
		if e != nil {
			fail(413, "TOO_LARGE")
			return
		}
		path := "/dashboard"
		if strings.HasSuffix(c.FullPath(), "/database") {
			path = "/database"
		}
		if strings.HasSuffix(c.FullPath(), "/logs/search") {
			path = "/logs/search"
		}
		req, e := http.NewRequestWithContext(ctx, "POST", "http://adapter"+path, bytes.NewReader(body))
		if e != nil {
			fail(502, "UPSTREAM")
			return
		}
		req.Header.Set("X-Actor", strconv.FormatInt(actor, 10))
		res, e := client.Do(req)
		if e != nil {
			if ctx.Err() != nil {
				fail(504, "TIMEOUT")
			} else {
				fail(502, "UPSTREAM")
			}
			return
		}
		defer res.Body.Close()
		data, e := io.ReadAll(io.LimitReader(res.Body, 20<<20))
		if e != nil || len(data) >= 20<<20 || res.Header.Get("Content-Type") != "application/json" {
			fail(502, "UPSTREAM")
			return
		}
		c.Data(res.StatusCode, "application/json", data)
	}
	g.GET("/access", serve)
	g.POST("/dashboard", serve)
	g.POST("/database", serve)
	g.POST("/logs/search", serve)
}
