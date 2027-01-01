package handler

import (
	"math"
	"net/http"

	"github.com/agoXQ/QuantLab/app/backtest/pb"
	"github.com/agoXQ/QuantLab/app/gateway/interfaces/middleware"
	"github.com/agoXQ/QuantLab/pkg/errors"
	"github.com/agoXQ/QuantLab/pkg/response"
	"github.com/gin-gonic/gin"
)

func (h *Handler) backtestBenchmark(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	caller, ok := requireLogin(c)
	if !ok {
		return
	}
	id, ok := parseID(c, "id")
	if !ok {
		return
	}
	if id > 1<<53-1 {
		response.Error(c, http.StatusBadRequest, errors.ErrInvalidParam)
		return
	}
	// Legacy report access tolerates an absent owner. Price lookup requires
	// an exact match even at the gateway.
	ctx := middleware.Outgoing(c)
	job, err := h.svc.Backtest.GetBacktest(ctx, &pb.GetBacktestRequest{JobId: id})
	if err != nil {
		grpcErr(c, err)
		return
	}
	if !ensureBacktestOwner(c, caller, job.GetJob()) {
		return
	}
	if job.Job.Id != id || job.Job.UserId != caller {
		response.Error(c, http.StatusForbidden, errors.ErrForbidden)
		return
	}
	out, err := h.svc.Backtest.GetBenchmark(ctx, &pb.GetBenchmarkRequest{JobId: id})
	if err != nil {
		grpcErr(c, err)
		return
	}
	if out.GetJobId() != id || out.StrategyId != job.Job.StrategyId || out.VersionId != job.Job.VersionId {
		response.Error(c, http.StatusForbidden, errors.ErrForbidden)
		return
	}
	var capital *float64
	if out.InitialCapital > 0 && !math.IsInf(out.InitialCapital, 0) {
		capital = &out.InitialCapital
	}
	points := make([]gin.H, 0, len(out.Points))
	if out.Status == "ok" {
		for _, p := range out.Points {
			if p.GetClose() > 0 && !math.IsInf(p.Close, 0) {
				points = append(points, gin.H{"trade_date": p.TradeDate, "close": p.Close})
			}
		}
	}
	response.OK(c, gin.H{"job_id": id, "strategy_id": out.StrategyId, "version_id": out.VersionId, "initial_capital": capital, "code": out.Code, "status": out.Status, "points": points})
}
