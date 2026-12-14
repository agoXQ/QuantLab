package handler

import (
	"github.com/agoXQ/QuantLab/app/gateway/interfaces/middleware"
	market "github.com/agoXQ/QuantLab/app/market/pb"
	training "github.com/agoXQ/QuantLab/app/training/pb"
	"github.com/agoXQ/QuantLab/pkg/response"
	"github.com/gin-gonic/gin"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"strconv"
	"strings"
)

func (h *Handler) chartContext(c *gin.Context) {
	if h.svc.MarketDashboard == nil {
		grpcErr(c, status.Error(codes.Unavailable, "dashboard unavailable"))
		return
	}
	out, err := h.svc.MarketDashboard.ChartContext(c.Request.Context(), &market.ChartContextRequest{Code: c.Param("code"), Start: c.Query("start"), End: c.Query("end"), Groups: c.Query("groups"), Source: c.Query("source"), Version: c.Query("version"), Before: c.Query("before")})
	if err != nil {
		grpcErr(c, err)
		return
	}
	response.OK(c, out.AsMap())
}
func (h *Handler) trainingChartContext(c *gin.Context) {
	if !h.requireTraining(c) {
		return
	}
	c.Header("Cache-Control", "private, no-store")
	from, e1 := strconv.ParseInt(c.Query("from_bar"), 10, 32)
	to, e2 := strconv.ParseInt(c.Query("to_bar"), 10, 32)
	for key := range c.Request.URL.Query() {
		if key != "from_bar" && key != "to_bar" && key != "groups" {
			grpcErr(c, status.Error(codes.InvalidArgument, "unexpected session parameter"))
			return
		}
	}
	if e1 != nil || e2 != nil || strings.TrimSpace(c.Query("groups")) == "" {
		grpcErr(c, status.Error(codes.InvalidArgument, "invalid chart request"))
		return
	}
	out, err := h.svc.Training.ChartContext(middleware.Outgoing(c), &training.ChartContextRequest{SessionId: c.Param("session_id"), FromBar: int32(from), ToBar: int32(to), Groups: c.Query("groups")})
	if err != nil {
		grpcErr(c, err)
		return
	}
	rows := make([]gin.H, 0, len(out.Rows))
	for _, r := range out.Rows {
		rows = append(rows, gin.H{"bar_index": r.BarIndex, "status": r.Status, "values": r.Values})
	}
	response.OK(c, gin.H{"version": out.Version, "rows": rows})
}
