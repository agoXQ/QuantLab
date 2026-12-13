package handler

import (
	"encoding/json"
	"io"
	"net/http"

	"github.com/agoXQ/QuantLab/app/gateway/interfaces/middleware"
	marketpb "github.com/agoXQ/QuantLab/app/market/pb"
	"github.com/agoXQ/QuantLab/pkg/errors"
	"github.com/agoXQ/QuantLab/pkg/response"
	"github.com/gin-gonic/gin"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"
)

func (h *Handler) registerAccountFormula(rg *gin.RouterGroup) {
	group := rg.Group("/watchlist/formula-data")
	group.GET("", h.accountFormulaRoute(func(c *gin.Context, client marketpb.AccountFormulaServiceClient) (any, error) {
		return client.Get(middleware.Outgoing(c), &emptypb.Empty{})
	}))
	group.PUT("", h.accountFormulaRoute(func(c *gin.Context, client marketpb.AccountFormulaServiceClient) (any, error) {
		var req *marketpb.AccountFormulaData
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 512<<10)
		decoder := json.NewDecoder(c.Request.Body)
		decoder.DisallowUnknownFields()
		if decoder.Decode(&req) != nil || req == nil || decoder.Decode(new(any)) != io.EOF {
			return nil, status.Error(codes.InvalidArgument, "账户公式数据格式无效")
		}
		return client.Replace(middleware.Outgoing(c), req)
	}))
	group.DELETE("", h.accountFormulaRoute(func(c *gin.Context, client marketpb.AccountFormulaServiceClient) (any, error) {
		return client.Revoke(middleware.Outgoing(c), &emptypb.Empty{})
	}))
}

func (h *Handler) accountFormulaRoute(fn func(*gin.Context, marketpb.AccountFormulaServiceClient) (any, error)) gin.HandlerFunc {
	return func(c *gin.Context) {
		if _, ok := requireLogin(c); !ok {
			return
		}
		c.Header("Cache-Control", "private, no-store")
		client := h.svc.AccountFormula
		if client == nil {
			response.Error(c, http.StatusServiceUnavailable, errors.New(50006, "账户公式数据暂不可用"))
			return
		}
		result, err := fn(c, client)
		if err != nil {
			grpcErr(c, err)
			return
		}
		response.OK(c, result)
	}
}
