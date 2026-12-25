package handler

import (
	"encoding/json"
	"io"
	"net/http"
	"time"

	"github.com/agoXQ/QuantLab/app/gateway/interfaces/middleware"
	"github.com/agoXQ/QuantLab/app/market/pb"
	"github.com/agoXQ/QuantLab/pkg/errors"
	"github.com/agoXQ/QuantLab/pkg/response"
	"github.com/gin-gonic/gin"
	"github.com/zeromicro/go-zero/zrpc"
	"google.golang.org/protobuf/encoding/protojson"
)

func (h *Handler) patternRequest(c *gin.Context) {
	client := h.svc.Pattern
	if client == nil {
		response.Error(c, 503, errors.New(50006, "形态服务不可用"))
		return
	}
	ctx := middleware.Outgoing(c)
	var r *pb.PatternResult
	var err error
	if c.Request.Method == http.MethodGet {
		r, err = client.Preview(ctx, &pb.PatternPreview{StockCode: c.Query("stock_code"), End: c.Query("end"), Sample: c.Query("sample") == "true"}, zrpc.WithCallTimeout(2500*time.Millisecond))
	} else {
		body, e := io.ReadAll(http.MaxBytesReader(c.Writer, c.Request.Body, 128<<10))
		q := new(pb.PatternQuery)
		if e != nil || protojson.Unmarshal(body, q) != nil {
			response.Error(c, 400, errors.ErrInvalidParam)
			return
		}
		if q.Universe == "watchlist" && c.GetHeader("Authorization") != "" && middleware.CallerID(c) == 0 {
			response.Error(c, 401, errors.ErrUnauthorized)
			return
		}
		r, err = client.Screen(ctx, q, zrpc.WithCallTimeout(5500*time.Millisecond))
	}
	if err != nil {
		grpcErr(c, err)
		return
	}
	response.OK(c, json.RawMessage(r.Json))
}
