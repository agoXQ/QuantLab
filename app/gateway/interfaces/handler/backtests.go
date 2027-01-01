package handler

import (
	"encoding/json"
	"net/http"

	"github.com/gin-gonic/gin"

	commonpb "github.com/agoXQ/QuantLab/api/common/v1"
	backtestpb "github.com/agoXQ/QuantLab/app/backtest/pb"
	"github.com/agoXQ/QuantLab/app/gateway/interfaces/middleware"
	strategypb "github.com/agoXQ/QuantLab/app/strategy/pb"
	"github.com/agoXQ/QuantLab/pkg/errors"
	"github.com/agoXQ/QuantLab/pkg/response"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// registerBacktests mounts /api/v1/backtests.
func (h *Handler) registerBacktests(rg *gin.RouterGroup) {
	b := rg.Group("/backtests")
	if h.svc.Backtest == nil {
		b.Use(func(c *gin.Context) {
			c.Abort()
			if _, ok := requireLogin(c); ok {
				grpcErr(c, status.Error(codes.Unavailable, "backtest service unavailable"))
			}
		})
	}
	b.POST("", h.backtestCreate)
	b.GET("", h.backtestList)
	b.GET("/:id", h.backtestGet)
	b.DELETE("/:id", h.backtestCancel)
	b.POST("/:id/hide", h.backtestHide)
	b.POST("/:id/retry", h.backtestRetry)
	b.GET("/:id/compare/:candidate", h.backtestComparison)
	b.GET("/:id/report", h.backtestReport)
	b.GET("/:id/benchmark", h.backtestBenchmark)
	b.GET("/:id/orders", h.backtestOrders)
	b.GET("/:id/trades", h.backtestTrades)
	b.GET("/:id/positions", h.backtestPositions)
	b.GET("/:id/explanations", h.backtestExplanations)
}

func (h *Handler) backtestCreate(c *gin.Context) {
	if _, ok := requireLogin(c); !ok {
		return
	}
	var req struct {
		TradingPlan        any                        `json:"trading_plan"`
		RequirePlanVersion int32                      `json:"require_plan_version"`
		DecisionPolicy     *backtestpb.DecisionPolicy `json:"decision_policy"`
		StrategyID         int64                      `json:"strategy_id" binding:"required"`
		VersionID          int64                      `json:"version_id"`
		StartDate          string                     `json:"start_date" binding:"required"`
		EndDate            string                     `json:"end_date" binding:"required"`
		ExecutionMode      string                     `json:"execution_mode"`
		RebalancePeriod    string                     `json:"rebalance_period"`
		FormulaProfile     string                     `json:"formula_profile"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, errors.ErrInvalidParam)
		return
	}
	if req.TradingPlan != nil || req.RequirePlanVersion != 0 && (req.RequirePlanVersion != 2 || req.DecisionPolicy != nil || req.RebalancePeriod != "" || req.ExecutionMode != "") {
		response.Error(c, http.StatusBadRequest, errors.ErrInvalidParam)
		return
	}
	if req.RequirePlanVersion == 2 {
		if !h.requirePlanSupport(c) {
			return
		}
		ctx := middleware.Outgoing(c)
		st, err := h.svc.Strategy.GetStrategy(ctx, &strategypb.GetStrategyRequest{StrategyId: req.StrategyID})
		if err != nil {
			grpcErr(c, err)
			return
		}
		if st.GetStrategy().GetAuthorId() != middleware.CallerID(c) {
			response.Error(c, http.StatusForbidden, errors.ErrForbidden)
			return
		}
		v, err := h.svc.Strategy.GetVersion(ctx, &strategypb.GetVersionRequest{VersionId: req.VersionID})
		if err != nil {
			grpcErr(c, err)
			return
		}
		if v.GetVersion().GetId() != req.VersionID || v.GetVersion().GetStrategyId() != req.StrategyID || v.GetVersion().GetTradingPlan().GetVersion() != 2 {
			response.Error(c, http.StatusBadRequest, errors.ErrInvalidParam)
			return
		}
	}
	// Outgoing forwards the authenticated caller id as "x-user-id"
	// gRPC metadata so the backtest service can stamp it on the job.
	out, err := h.svc.Backtest.CreateBacktest(middleware.Outgoing(c), &backtestpb.CreateBacktestRequest{
		RequirePlanVersion: req.RequirePlanVersion, DecisionPolicy: req.DecisionPolicy, StrategyId: req.StrategyID, VersionId: req.VersionID,
		StartDate: req.StartDate, EndDate: req.EndDate,
		ExecutionMode: req.ExecutionMode, RebalancePeriod: req.RebalancePeriod, FormulaProfile: req.FormulaProfile,
	})
	if err != nil {
		grpcErr(c, err)
		return
	}
	response.Created(c, gin.H{"job_id": out.JobId})
}

func (h *Handler) backtestList(c *gin.Context) {
	caller, ok := requireLogin(c)
	if !ok {
		return
	}
	// Prefer the explicit user_id query param (the frontend sends it);
	// fall back to the caller id resolved from the JWT so a request
	// without the param still returns the caller's own jobs.
	uid := queryInt64(c, "user_id")
	if uid <= 0 {
		uid = caller
	}
	if uid != caller {
		response.Error(c, http.StatusForbidden, errors.ErrForbidden)
		return
	}
	out, err := h.svc.Backtest.ListBacktests(middleware.Outgoing(c), &backtestpb.ListBacktestsRequest{
		VisibleOnly: c.Query("visible_only") == "1", UserId: uid, IncludeSummary: c.Query("summary") == "1",
		StrategyId: queryInt64(c, "strategy_id"),
		VersionId:  queryInt64(c, "version_id"),
		Cursor:     &commonpb.Cursor{NextCursor: queryCursor(c)},
		Limit:      queryLimit(c),
	})
	if err != nil {
		grpcErr(c, err)
		return
	}
	data := gin.H{"items": out.Jobs, "next_cursor": out.GetCursor().GetNextCursor()}
	if c.Query("summary") == "1" {
		ids := []int64{}
		for _, job := range out.Jobs {
			if job.VersionId > 0 {
				ids = append(ids, job.VersionId)
			}
		}
		if len(ids) > 0 && h.svc.Strategy != nil {
			labels, e := h.resolveLabels(c, ids)
			if e == nil {
				data["labels"] = labels
			}
		}
		data["summaries"] = out.Summaries
	}
	response.OKWithMeta(c, data, out.Cursor)
}

func (h *Handler) backtestGet(c *gin.Context) {
	caller, ok := requireLogin(c)
	if !ok {
		return
	}
	id, ok := parseID(c, "id")
	if !ok {
		return
	}
	out, err := h.svc.Backtest.GetBacktest(middleware.Outgoing(c), &backtestpb.GetBacktestRequest{JobId: id})
	if err != nil {
		grpcErr(c, err)
		return
	}
	if !ensureBacktestOwner(c, caller, out.GetJob()) {
		return
	}
	// Preserve zero-valued rates so a free trade is distinct from missing configuration.
	var config any
	if x := out.Config; x != nil {
		config = struct {
			*backtestpb.BacktestConfig
			Commission float64 `json:"commission_rate"`
			Slippage   float64 `json:"slippage_rate"`
			Tax        float64 `json:"tax_rate"`
		}{x, x.CommissionRate, x.SlippageRate, x.TaxRate}
	}
	response.OK(c, gin.H{"job": out.Job, "config": config})
}

func (h *Handler) backtestHide(c *gin.Context) {
	if _, ok := requireLogin(c); !ok {
		return
	}
	id, ok := parseID(c, "id")
	if !ok {
		return
	}
	if _, err := h.svc.Backtest.HideBacktest(middleware.Outgoing(c), &backtestpb.HideBacktestRequest{JobId: id}); err != nil {
		grpcErr(c, err)
		return
	}
	response.NoContent(c)
}

func (h *Handler) backtestCancel(c *gin.Context) {
	caller, ok := requireLogin(c)
	if !ok {
		return
	}
	id, ok := parseID(c, "id")
	if !ok {
		return
	}
	if !h.ensureBacktestOwnerByID(c, caller, id) {
		return
	}
	if _, err := h.svc.Backtest.CancelBacktest(middleware.Outgoing(c), &backtestpb.CancelBacktestRequest{JobId: id}); err != nil {
		grpcErr(c, err)
		return
	}
	response.NoContent(c)
}

func (h *Handler) backtestRetry(c *gin.Context) {
	caller, ok := requireLogin(c)
	if !ok {
		return
	}
	id, ok := parseID(c, "id")
	if !ok {
		return
	}
	if !h.ensureBacktestOwnerByID(c, caller, id) {
		return
	}
	out, err := h.svc.Backtest.RetryBacktest(middleware.Outgoing(c), &backtestpb.RetryBacktestRequest{JobId: id})
	if err != nil {
		grpcErr(c, err)
		return
	}
	response.OK(c, gin.H{"job": out.Job})
}

func (h *Handler) backtestReport(c *gin.Context) {
	caller, ok := requireLogin(c)
	if !ok {
		return
	}
	id, ok := parseID(c, "id")
	if !ok {
		return
	}
	if !h.ensureBacktestOwnerByID(c, caller, id) {
		return
	}
	out, err := h.svc.Backtest.GetReport(middleware.Outgoing(c), &backtestpb.GetReportRequest{JobId: id})
	if err != nil {
		grpcErr(c, err)
		return
	}
	response.OK(c, gin.H{"report": backtestReportPayload(id, out.Report), "has_report": out.Report != nil})
}

func (h *Handler) backtestTrades(c *gin.Context) {
	caller, ok := requireLogin(c)
	if !ok {
		return
	}
	id, ok := parseID(c, "id")
	if !ok {
		return
	}
	if !h.ensureBacktestOwnerByID(c, caller, id) {
		return
	}
	out, err := h.svc.Backtest.GetTrades(middleware.Outgoing(c), &backtestpb.GetTradesRequest{
		JobId: id, Cursor: &commonpb.Cursor{NextCursor: queryCursor(c)}, Limit: queryLimit(c),
	})
	if err != nil {
		grpcErr(c, err)
		return
	}
	response.OKWithMeta(c, gin.H{"items": ensureBacktestTrades(out.Trades)}, out.Cursor)
}

func (h *Handler) backtestOrders(c *gin.Context) {
	caller, ok := requireLogin(c)
	if !ok {
		return
	}
	id, ok := parseID(c, "id")
	if !ok {
		return
	}
	if !h.ensureBacktestOwnerByID(c, caller, id) {
		return
	}
	// Explicit cursor opts into pagination. Legacy clients read the full stream.
	var limit int32
	if c.Query("cursor") != "" {
		limit = queryLimit(c)
	}
	out, err := h.svc.Backtest.GetOrders(middleware.Outgoing(c), &backtestpb.GetOrdersRequest{
		JobId: id, Cursor: &commonpb.Cursor{NextCursor: queryCursor(c)}, Limit: limit,
	})
	if err != nil {
		grpcErr(c, err)
		return
	}
	response.OKWithMeta(c, gin.H{"items": ensureBacktestOrders(out.Orders)}, out.Cursor)
}

func (h *Handler) backtestPositions(c *gin.Context) {
	caller, ok := requireLogin(c)
	if !ok {
		return
	}
	id, ok := parseID(c, "id")
	if !ok {
		return
	}
	if !h.ensureBacktestOwnerByID(c, caller, id) {
		return
	}
	out, err := h.svc.Backtest.GetPositions(middleware.Outgoing(c), &backtestpb.GetPositionsRequest{
		JobId: id, TradeDate: c.Query("trade_date"),
	})
	if err != nil {
		grpcErr(c, err)
		return
	}
	positions := ensureBacktestPositions(out.Positions)
	response.OK(c, gin.H{"items": positions, "positions": positions})
}

func (h *Handler) backtestExplanations(c *gin.Context) {
	caller, ok := requireLogin(c)
	if !ok {
		return
	}
	id, ok := parseID(c, "id")
	if !ok {
		return
	}
	if !h.ensureBacktestOwnerByID(c, caller, id) {
		return
	}
	out, err := h.svc.Backtest.GetExplanations(middleware.Outgoing(c), &backtestpb.GetExplanationsRequest{
		JobId: id,
		Limit: queryLimit(c),
	})
	if err != nil {
		grpcErr(c, err)
		return
	}
	response.OK(c, gin.H{"items": ensureBacktestExplanations(out.Items)})
}

func (h *Handler) ensureBacktestOwnerByID(c *gin.Context, callerID, jobID int64) bool {
	out, err := h.svc.Backtest.GetBacktest(middleware.Outgoing(c), &backtestpb.GetBacktestRequest{JobId: jobID})
	if err != nil {
		grpcErr(c, err)
		return false
	}
	return ensureBacktestOwner(c, callerID, out.GetJob())
}

func ensureBacktestOwner(c *gin.Context, callerID int64, job *backtestpb.BacktestJob) bool {
	if job == nil {
		response.Error(c, http.StatusNotFound, errors.ErrNotFound)
		return false
	}
	if job.GetUserId() > 0 && job.GetUserId() != callerID {
		response.Error(c, http.StatusForbidden, errors.ErrForbidden)
		return false
	}
	return true
}

func backtestReportPayload(jobID int64, report *backtestpb.PerformanceReport) gin.H {
	payload := gin.H{
		"job_id":        jobID,
		"annual_return": float64(0),
		"total_return":  float64(0),
		"sharpe_ratio":  float64(0),
		"max_drawdown":  float64(0),
		"win_rate":      float64(0),
		"volatility":    float64(0),
		"beta":          float64(0),
		"alpha":         float64(0),
		"equity_curve":  []gin.H{},
	}
	if report == nil {
		return payload
	}
	payload["job_id"] = report.JobId
	payload["annual_return"] = report.AnnualReturn
	payload["cagr"] = report.Cagr
	payload["years"] = report.Years
	payload["cagr_reason"] = report.CagrReason
	payload["cycle_metrics"] = report.CycleMetrics
	payload["total_return"] = report.TotalReturn
	payload["sharpe_ratio"] = report.SharpeRatio
	payload["max_drawdown"] = report.MaxDrawdown
	payload["win_rate"] = report.WinRate
	payload["volatility"] = report.Volatility
	payload["beta"] = report.Beta
	payload["alpha"] = report.Alpha
	curve := make([]gin.H, 0, len(report.EquityCurve))
	for _, point := range report.EquityCurve {
		curve = append(curve, gin.H{
			"trade_date":  point.TradeDate,
			"total_asset": point.TotalAsset,
			"nav":         1 + point.Return,
			"drawdown":    point.Drawdown,
			"return_rate": point.Return,
		})
	}
	payload["equity_curve"] = curve
	return payload
}

func ensureBacktestTrades(trades []*backtestpb.Trade) []*backtestpb.Trade {
	if trades == nil {
		return []*backtestpb.Trade{}
	}
	return trades
}

func ensureBacktestOrders(orders []*backtestpb.Order) []*backtestpb.Order {
	if orders == nil {
		return []*backtestpb.Order{}
	}
	return orders
}

func ensureBacktestPositions(positions []*backtestpb.Position) []*backtestpb.Position {
	if positions == nil {
		return []*backtestpb.Position{}
	}
	return positions
}

func ensureBacktestExplanations(items []*backtestpb.BacktestExplanation) []*backtestpb.BacktestExplanation {
	if items == nil {
		return []*backtestpb.BacktestExplanation{}
	}
	return items
}

// Probe both sides during a rolling upgrade. Older protobuf readers ignore
// unknown fields, so a successful RPC alone cannot guarantee a V2 snapshot.
func (h *Handler) requirePlanSupport(c *gin.Context) bool {
	user, ok := requireLogin(c)
	if !ok {
		return false
	}
	if h.svc.Strategy != nil && h.svc.Backtest != nil {
		ctx := middleware.Outgoing(c)
		st, err := h.svc.Strategy.ListStrategies(ctx, &strategypb.ListStrategiesRequest{AuthorId: user, Limit: 1})
		if err == nil && st.GetSupportedPlanVersion() == 2 {
			bt, err := h.svc.Backtest.ListBacktests(ctx, &backtestpb.ListBacktestsRequest{UserId: user, Limit: 1})
			if err == nil && bt.GetSupportedPlanVersion() == 2 {
				return true
			}
		}
	}
	grpcErr(c, status.Error(codes.Unavailable, "服务尚未支持七步策略"))
	return false
}

func (h *Handler) planSupport(c *gin.Context) {
	if h.requirePlanSupport(c) {
		response.OK(c, gin.H{"version": 2})
	}
}

func (h *Handler) backtestComparison(c *gin.Context) {
	if _, ok := requireLogin(c); !ok {
		return
	}
	id, ok := parseID(c, "id")
	if !ok {
		return
	}
	other, ok := parseID(c, "candidate")
	if !ok {
		return
	}
	out, e := h.svc.Backtest.WebComparison(middleware.Outgoing(c), &backtestpb.ComparisonQuery{Baseline: id, Candidate: other, ExpectedChanges: c.QueryArray("change")})
	if e != nil {
		grpcErr(c, e)
		return
	}
	response.OK(c, json.RawMessage(out.DataJson))
}
