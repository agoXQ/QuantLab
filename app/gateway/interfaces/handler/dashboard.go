package handler

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	backtestpb "github.com/agoXQ/QuantLab/app/backtest/pb"
	"github.com/agoXQ/QuantLab/app/gateway/interfaces/middleware"
	userpb "github.com/agoXQ/QuantLab/app/user/pb"
	"github.com/agoXQ/QuantLab/pkg/errors"
	"github.com/agoXQ/QuantLab/pkg/response"
)

var dashboardLocation = time.FixedZone("Asia/Shanghai", 8*60*60)

func dashboardWindow(now time.Time) (activeSince, todayStart, tomorrowStart time.Time) {
	local := now.In(dashboardLocation)
	year, month, day := local.Date()
	todayStart = time.Date(year, month, day, 0, 0, 0, 0, dashboardLocation)
	return now.Add(-30 * 24 * time.Hour), todayStart, todayStart.AddDate(0, 0, 1)
}

func (h *Handler) registerDashboard(rg *gin.RouterGroup) {
	rg.GET("/dashboard/metrics", h.dashboardMetrics)
}

func (h *Handler) dashboardMetrics(c *gin.Context) {
	if h.svc == nil || h.svc.Backtest == nil || h.svc.User == nil {
		response.Error(c, http.StatusServiceUnavailable, errors.New(50006, "dashboard metrics service unavailable"))
		return
	}
	activeSince, todayStart, tomorrowStart := dashboardWindow(time.Now())
	ctx := middleware.Outgoing(c)
	backtests, err := h.svc.Backtest.GetDashboardMetrics(ctx, &backtestpb.GetDashboardMetricsRequest{
		ActiveSinceUnix: activeSince.Unix(), TodayStartUnix: todayStart.Unix(), TomorrowStartUnix: tomorrowStart.Unix(),
	})
	if err != nil {
		grpcErr(c, err)
		return
	}
	creators, err := h.svc.User.CountCreators(ctx, &userpb.CountCreatorsRequest{})
	if err != nil {
		grpcErr(c, err)
		return
	}
	response.OK(c, gin.H{
		"active_strategies":  backtests.ActiveStrategies,
		"today_backtests":    backtests.TodayBacktests,
		"community_creators": creators.Count,
	})
}
