package handler

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"time"

	"github.com/agoXQ/QuantLab/app/mcp/interfaces/control"
	"github.com/agoXQ/QuantLab/app/mcp/pb"
	"github.com/gin-gonic/gin"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
)

func (h *Handler) registerMCP(r *gin.RouterGroup) {
	var client pb.MCPControlClient
	if addr := os.Getenv("MCP_CONTROL_ADDR"); addr != "" {
		creds, e := control.Credentials(false)
		if e != nil {
			panic(e)
		}
		conn, e := grpc.NewClient(addr, grpc.WithTransportCredentials(creds))
		if e != nil {
			panic(e)
		}
		client = pb.NewMCPControlClient(conn)
	}
	mountControl(r, client, os.Getenv("MCP_PUBLIC_ORIGIN"))
	h.mountQuota(r, client, os.Getenv("MCP_PUBLIC_ORIGIN"))
}
func mountControl(r *gin.RouterGroup, client pb.MCPControlClient, origin string) {
	group := r.Group("/mcp")
	handle := func(action string) gin.HandlerFunc {
		return func(c *gin.Context) {
			c.Header("Cache-Control", "no-store")
			owner, ok := requireLogin(c)
			if !ok {
				return
			}
			if client == nil || origin == "" {
				c.AbortWithStatus(503)
				return
			}
			if c.Request.Method == "POST" && (c.GetHeader("Origin") != origin || c.GetHeader("X-QuantLab-Control") != "1" || c.ContentType() != "application/json") {
				c.AbortWithStatus(403)
				return
			}
			subject := &pb.Subject{Owner: owner, Id: c.Param("id")}
			ctx, cancel := context.WithTimeout(c.Request.Context(), 5*time.Second)
			defer cancel()
			var out proto.Message
			var e error
			switch action {
			case "intent":
				out, e = client.GetIntent(ctx, subject)
			case "confirm":
				var body struct {
					Approve *bool  `json:"approve"`
					Digest  string `json:"digest"`
				}
				decoder := json.NewDecoder(http.MaxBytesReader(c.Writer, c.Request.Body, 1024))
				decoder.DisallowUnknownFields()
				if decoder.Decode(&body) != nil || decoder.Decode(new(any)) != io.EOF || body.Approve == nil || body.Digest == "" {
					c.AbortWithStatus(400)
					return
				}
				out, e = client.DecideIntent(ctx, &pb.IntentDecision{Subject: subject, Approve: *body.Approve, Digest: body.Digest})
			case "consent":
				out, e = client.GetConsent(ctx, subject)
			case "decide":
				var body struct {
					Approve             *bool    `json:"approve"`
					Scopes              []string `json:"scopes"`
					Minutes             int32    `json:"minutes"`
					Tasks               int32    `json:"tasks"`
					ConfirmationVersion int32    `json:"confirmation_version"`
				}
				decoder := json.NewDecoder(http.MaxBytesReader(c.Writer, c.Request.Body, 16384))
				decoder.DisallowUnknownFields()
				if decoder.Decode(&body) != nil || decoder.Decode(new(any)) != io.EOF || body.Approve == nil {
					c.AbortWithStatus(400)
					return
				}
				out, e = client.DecideConsent(ctx, &pb.Decision{Subject: subject, Approve: *body.Approve, Scopes: body.Scopes, Minutes: body.Minutes, Tasks: body.Tasks, ConfirmationVersion: body.ConfirmationVersion})
			case "audit":
				out, e = client.ListAudit(ctx, &pb.AuditQuery{Owner: owner, Filter: c.Query("filter"), Cursor: c.Query("cursor"), Limit: 20})
			case "grants":
				out, e = client.ListGrants(ctx, subject)
			case "revoke":
				out, e = client.RevokeGrant(ctx, subject)
			}
			if e != nil {
				if status.Code(e) == codes.FailedPrecondition {
					c.AbortWithStatus(409)
					return
				}
				if status.Code(e) == codes.InvalidArgument {
					c.AbortWithStatus(400)
					return
				}
				if status.Code(e) == codes.NotFound {
					c.AbortWithStatus(404)
				} else {
					c.AbortWithStatus(503)
				}
				return
			}
			b, e := (protojson.MarshalOptions{UseProtoNames: true, EmitUnpopulated: true}).Marshal(out)
			if e != nil {
				c.AbortWithStatus(500)
				return
			}
			c.JSON(200, gin.H{"code": 0, "message": "success", "data": json.RawMessage(b)})
		}
	}
	group.GET("/consents/:id", handle("consent"))
	group.POST("/consents/:id/decision", handle("decide"))
	group.GET("/intents/:id", handle("intent"))
	group.POST("/intents/:id/decision", handle("confirm"))
	group.GET("/audit", handle("audit"))
	group.GET("/grants", handle("grants"))
	group.POST("/grants/:id/revoke", handle("revoke"))
}
