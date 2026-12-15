package handler

import (
	"context"
	"github.com/agoXQ/QuantLab/app/gateway/interfaces/middleware"
	"github.com/agoXQ/QuantLab/app/mcp/pb"
	user "github.com/agoXQ/QuantLab/app/user/pb"
	"github.com/gin-gonic/gin"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
)

func quotaFailure(c *gin.Context, code int, msg string) {
	c.AbortWithStatusJSON(code, gin.H{"code": code, "message": msg})
}
func (h *Handler) mountQuota(r *gin.RouterGroup, client pb.MCPControlClient, origin string) {
	r.GET("/mcp/quota", func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		owner, ok := requireLogin(c)
		if !ok {
			return
		}
		if h.svc.User == nil || client == nil {
			quotaFailure(c, 503, "额度暂不可用")
			return
		}
		ctx, cancel := context.WithTimeout(middleware.Outgoing(c), 5*time.Second)
		defer cancel()
		u, err := h.svc.User.GetUser(ctx, &user.GetUserRequest{UserId: owner})
		if err != nil {
			quotaFailure(c, 503, "账号状态暂不可用")
			return
		}
		if u.GetUser().GetId() != owner || u.GetUser().GetStatus() != 1 {
			quotaFailure(c, 403, "账号不可用")
			return
		}
		q, err := client.GetMyQuota(ctx, &pb.Subject{Owner: owner})
		if err != nil || q == nil {
			quotaFailure(c, 503, "额度暂不可用")
			return
		}
		c.JSON(200, gin.H{"code": 0, "data": gin.H{"limit": q.Limit, "used": q.Used, "remaining": q.Remaining, "source": q.Source}})
	})
	g := r.Group("/mcp/quota-admin")
	g.Use(func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		actor, ok := requireLogin(c)
		if !ok {
			return
		}
		admin, err := strconv.ParseInt(os.Getenv("MCP_QUOTA_ADMIN_ID"), 10, 64)
		enabled := err == nil && actor == admin && origin != "" && client != nil && h.svc.User != nil
		if enabled {
			ctx, cancel := context.WithTimeout(middleware.Outgoing(c), 3*time.Second)
			defer cancel()
			u, e := h.svc.User.GetUser(ctx, &user.GetUserRequest{UserId: actor})
			enabled = e == nil && u.GetUser().GetId() == actor && u.GetUser().GetStatus() == 1
		}
		if c.Request.Method == "GET" {
			c.AbortWithStatusJSON(200, gin.H{"code": 0, "data": gin.H{"enabled": enabled}})
			return
		}
		if !enabled || len(c.Request.Header.Values("Origin")) != 1 || c.GetHeader("Origin") != origin || c.GetHeader("X-QuantLab-Control") != "1" || c.ContentType() != "application/json" {
			quotaFailure(c, 403, "无管理权限")
			return
		}
		c.Next()
	})
	g.GET("", func(*gin.Context) {})
	handle := func(update bool) gin.HandlerFunc {
		return func(c *gin.Context) {
			var body struct {
				Email, ID, Version, Reason, Mode string
				Limit                            *int64
			}
			c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 4096)
			if c.ShouldBindJSON(&body) != nil {
				quotaFailure(c, 400, "请求格式错误")
				return
			}
			email := strings.ToLower(strings.TrimSpace(body.Email))
			local, domain, ok := strings.Cut(email, "@")
			if !ok || len(email) > 254 || local == "" || domain == "" || strings.ContainsAny(domain, "@") || strings.ContainsAny(email, " \t\r\n") {
				quotaFailure(c, 400, "请填写完整注册邮箱")
				return
			}
			ctx, cancel := context.WithTimeout(middleware.Outgoing(c), 5*time.Second)
			defer cancel()
			target, e := h.svc.User.ResolveQuotaTarget(ctx, &user.QuotaEmail{Email: email})
			if status.Code(e) == codes.NotFound {
				quotaFailure(c, 404, "未找到唯一匹配的账号")
				return
			}
			if e != nil || target.GetId() <= 0 {
				quotaFailure(c, 503, "账号查询不可用")
				return
			}
			id := strconv.FormatInt(target.Id, 10)
			req := &pb.QuotaRequest{Actor: middleware.CallerID(c), Target: target.Id, Mode: "lookup"}
			if update {
				if body.ID != id {
					quotaFailure(c, 409, "邮箱绑定已变更，请重新查询")
					return
				}
				version, err := strconv.ParseInt(body.Version, 10, 64)
				if err != nil || version < 0 || (body.Mode != "set" && body.Mode != "reset") || (body.Mode == "set" && body.Limit == nil) {
					quotaFailure(c, 400, "请检查额度和版本")
					return
				}
				req.Mode, req.Version, req.Reason = body.Mode, version, body.Reason
				if body.Limit != nil {
					req.Limit = *body.Limit
				}
			}
			q, e := client.ManageQuota(ctx, req)
			if e != nil {
				switch status.Code(e) {
				case codes.Aborted:
					quotaFailure(c, 409, "额度已变更，请重新查询")
				case codes.InvalidArgument:
					quotaFailure(c, 400, "请检查额度和调整原因")
				case codes.PermissionDenied:
					quotaFailure(c, 403, "无管理权限")
				default:
					quotaFailure(c, 503, "请重新查询以核实额度")
				}
				return
			}
			hint := string([]rune(local)[:1]) + "***@" + domain
			c.JSON(200, gin.H{"code": 0, "data": gin.H{"id": id, "hint": hint, "source": q.Source, "limit": q.Limit, "used": q.Used, "remaining": q.Remaining, "version": strconv.FormatInt(q.Version, 10)}})
		}
	}
	g.POST("/lookup", handle(false))
	g.POST("/update", handle(true))
}
