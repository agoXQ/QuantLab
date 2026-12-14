package handler

import (
	"github.com/agoXQ/QuantLab/app/gateway/interfaces/middleware"
	"github.com/agoXQ/QuantLab/app/market/pb"
	"github.com/agoXQ/QuantLab/pkg/response"
	"github.com/gin-gonic/gin"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/types/known/structpb"
	"io"
	"net/http"
)

func (h *Handler) breadth(detail bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("Cache-Control", "private, no-store")
		var q pb.BreadthRequest
		raw, e := io.ReadAll(http.MaxBytesReader(c.Writer, c.Request.Body, 128<<10))
		if e != nil || protojson.Unmarshal(raw, &q) != nil {
			grpcErr(c, status.Error(codes.InvalidArgument, "请求格式无效"))
			return
		}
		if q.Scope == "watchlist" && c.GetHeader("Authorization") != "" && middleware.CallerID(c) == 0 {
			grpcErr(c, status.Error(codes.Unauthenticated, "请重新登录"))
			return
		}
		client := h.svc.MarketDashboard
		if client == nil {
			grpcErr(c, status.Error(codes.Unavailable, "市场宽度暂不可用"))
			return
		}
		var data *structpb.Struct
		if detail {
			data, e = client.BreadthDetails(middleware.Outgoing(c), &q)
		} else {
			data, e = client.Breadth(middleware.Outgoing(c), &q)
		}
		if e != nil {
			grpcErr(c, e)
			return
		}
		response.OK(c, data.AsMap())
	}
}
