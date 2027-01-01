package handler

import (
	"context"
	"encoding/json"
	"github.com/agoXQ/QuantLab/app/gateway/interfaces/middleware"
	user "github.com/agoXQ/QuantLab/app/user/pb"
	apperr "github.com/agoXQ/QuantLab/pkg/errors"
	"github.com/agoXQ/QuantLab/pkg/forwardissue"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"net/http"
	"os"
	"strconv"
	"time"

	"github.com/agoXQ/QuantLab/app/backtest/pb"
	"github.com/agoXQ/QuantLab/pkg/privatecommand"
	"github.com/agoXQ/QuantLab/pkg/response"
	"github.com/gin-gonic/gin"
	"github.com/zeromicro/go-zero/zrpc"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func init() {
	zrpc.DontLogClientContentForMethod(pb.ForwardService_Remove_FullMethodName)
	zrpc.DontLogClientContentForMethod(pb.ForwardService_AdminSeasons_FullMethodName)
	zrpc.DontLogClientContentForMethod(pb.ForwardService_PreviewSeason_FullMethodName)
	zrpc.DontLogClientContentForMethod(pb.ForwardService_CreateSeason_FullMethodName)
	zrpc.DontLogClientContentForMethod(pb.ForwardService_SeasonRequest_FullMethodName)
	zrpc.DontLogClientContentForMethod(pb.ForwardService_Preview_FullMethodName)
	zrpc.DontLogClientContentForMethod(pb.ForwardService_Create_FullMethodName)
}

type forwardCall func(context.Context, *pb.ForwardRequest, ...grpc.CallOption) (*pb.ForwardResult, error)

func (h *Handler) registerForward(r *gin.RouterGroup) {
	if os.Getenv("FORWARD_ENABLED") != "true" {
		return
	}
	g := r.Group("/forward")
	endpoint := func(op string, public bool) gin.HandlerFunc {
		return func(c *gin.Context) {
			c.Header("Cache-Control", "private, no-store")
			var owner int64
			if !public {
				var ok bool
				owner, ok = requireLogin(c)
				if !ok {
					return
				}
			}
			if op == "admin_seasons" || op == "preview_season" || op == "create_season" || op == "season_request" {
				if h.svc.User == nil {
					grpcErr(c, status.Error(codes.Unavailable, "用户服务不可用"))
					return
				}
				u, err := h.svc.User.GetUser(middleware.Outgoing(c), &user.GetUserRequest{UserId: owner})
				if err != nil {
					grpcErr(c, status.Error(codes.Unavailable, "用户服务不可用"))
					return
				}
				if u.GetUser().GetId() != owner || u.GetUser().GetStatus() != 1 {
					grpcErr(c, status.Error(codes.PermissionDenied, "账户无效"))
					return
				}
			}
			svc := h.svc.Forward
			if svc == nil {
				grpcErr(c, status.Error(codes.Unavailable, "模拟盘未启用"))
				return
			}
			p := map[string]any{}
			if op == "preview" || op == "create" || op == "preview_season" || op == "create_season" {
				c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 16384)
				if c.ShouldBindJSON(&p) != nil || p == nil {
					grpcErr(c, status.Error(codes.InvalidArgument, "输入无效"))
					return
				}
			} else {
				for _, k := range []string{"account_id", "season_id", "entry_id"} {
					if v := c.Param(k); v != "" {
						p[k] = v
					}
				}
				if op == "list" {
					p["group"] = c.Query("group")
					p["limit"] = c.Query("limit")
				}
				if op == "orders" || op == "daily" || op == "list" || op == "stop" {
					p["cursor"] = queryCursor(c)
				}
			}
			b, e := json.Marshal(p)
			if e != nil {
				grpcErr(c, status.Error(codes.InvalidArgument, "输入无效"))
				return
			}
			req := &pb.ForwardRequest{Body: b, Operation: op, Key: c.GetHeader("Idempotency-Key")}
			ctx := c.Request.Context()
			if !public {
				ctx = privatecommand.Sign(ctx, owner, req)
			}
			call := map[string]forwardCall{"preview": svc.Preview, "create": svc.Create, "remove": svc.Remove,
				"admin_seasons":  svc.AdminSeasons,
				"preview_season": svc.PreviewSeason,
				"create_season":  svc.CreateSeason,
				"season_request": svc.SeasonRequest,
				"list":           svc.List, "detail": svc.Detail, "stop": svc.Stop, "orders": svc.Orders, "daily": svc.Daily, "seasons": svc.Seasons, "board": svc.Board, "entry": svc.Entry}[op]
			var opts []grpc.CallOption
			if op == "preview" || op == "create" {
				opts = append(opts, zrpc.WithCallTimeout(12*time.Second))
			}
			res, e := call(ctx, req, opts...)
			if e != nil {
				for _, d := range status.Convert(e).Details() {
					if info, ok := d.(*errdetails.ErrorInfo); ok && info.Domain == "forward" {
						code, _ := strconv.Atoi(info.Reason)
						if problem := forwardissue.Lookup(code, info.Metadata["slot"]); problem != nil {
							response.Error(c, problem.HTTP, apperr.New(code, problem.Error()))
							return
						}
					}
				}
				grpcErr(c, e)
				return
			}
			if op == "create" || op == "create_season" {
				response.Created(c, json.RawMessage(res.Body))
				return
			}
			response.OK(c, json.RawMessage(res.Body))
		}
	}
	g.POST("/accounts/:account_id/remove", endpoint("remove", false))
	g.GET("/admin/seasons", endpoint("admin_seasons", false))
	g.GET("/admin/seasons/request", endpoint("season_request", false))
	g.POST("/admin/seasons/preview", endpoint("preview_season", false))
	g.POST("/admin/seasons", endpoint("create_season", false))
	g.POST("/preview", endpoint("preview", false))
	g.POST("/accounts", endpoint("create", false))
	g.GET("/accounts", endpoint("list", false))
	g.GET("/accounts/:account_id", endpoint("detail", false))
	g.POST("/accounts/:account_id/stop", endpoint("stop", false))
	g.GET("/accounts/:account_id/orders", endpoint("orders", false))
	g.GET("/accounts/:account_id/daily", endpoint("daily", false))
	g.GET("/seasons", endpoint("seasons", true))
	g.GET("/seasons/:season_id/board", endpoint("board", true))
	g.GET("/seasons/:season_id/entries/:entry_id", endpoint("entry", true))
}
