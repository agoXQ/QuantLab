package handler

import (
	"math"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	commonpb "github.com/agoXQ/QuantLab/api/common/v1"
	"github.com/agoXQ/QuantLab/app/gateway/interfaces/middleware"
	trainingpb "github.com/agoXQ/QuantLab/app/training/pb"
	"github.com/agoXQ/QuantLab/pkg/errors"
	"github.com/agoXQ/QuantLab/pkg/response"
)

func (h *Handler) registerTrainings(rg *gin.RouterGroup) {
	t := rg.Group("/trainings")
	t.POST("", h.trainingCreate)
	t.GET("/batches/:batch_id/opportunities", h.trainingListOpportunities)
	t.POST("/opportunities/:opportunity_id/sessions", h.trainingStartSession)
	t.GET("/sessions/:session_id", h.trainingGetSession)
	t.GET("/active-session", h.trainingGetActiveSession)
	t.GET("/sessions/:session_id/bars", h.trainingListSessionBars)
	t.GET("/sessions/:session_id/chart-context", h.trainingChartContext)
	t.POST("/sessions/:session_id/advance", h.trainingAdvanceStage)
	t.POST("/sessions/:session_id/orders", h.trainingPlaceOrder)
	t.POST("/sessions/:session_id/complete", h.trainingCompleteSession)
	t.GET("/sessions/:session_id/result", h.trainingGetResult)
	t.GET("/sessions/:session_id/replay", h.trainingGetReplay)
	t.POST("/orders/:order_id/cancel", h.trainingCancelOrder)
	t.GET("/account", h.trainingGetAccount)
	t.POST("/account/reset", h.trainingResetAccount)
	t.GET("/overview", h.trainingOverview)
	t.GET("/records", h.trainingListRecords)
	t.GET("/records/heatmap", h.trainingHeatmap)
}

func (h *Handler) trainingCreate(c *gin.Context) {
	if !h.requireTraining(c) {
		return
	}
	var req trainingCreateRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, errors.ErrInvalidParam)
		return
	}
	if req.Community != nil && req.FormulaID != "" {
		response.Error(c, 400, errors.ErrInvalidParam)
		return
	}
	if !h.verifySource(c, req.Community, req.FormulaText, req.FormulaProfile, req.SourceStrategyID, req.SourceVersionID) {
		return
	}
	out, err := h.svc.Training.CreateTraining(middleware.Outgoing(c), &trainingpb.CreateTrainingRequest{
		Mode: modeFromString(req.Mode), FormulaId: req.FormulaID, FormulaText: req.FormulaText, FormulaProfile: req.FormulaProfile, Market: req.Market, Exchange: req.Exchange,
		SelectedDate: req.SelectedDate, AdjustmentType: req.AdjustmentType, BarCount: int32(req.BarCount),
		FilterConfig: req.FilterConfig, FeeConfig: req.FeeConfig, OrderConfig: req.OrderConfig.toProto(), MarginConfig: req.MarginConfig,
		ClientRequestId: req.ClientRequestID, SourceStrategyId: req.SourceStrategyID, SourceVersionId: req.SourceVersionID,
	})
	if err != nil {
		grpcErr(c, err)
		return
	}
	response.Created(c, gin.H{"batch_id": out.BatchId, "opportunities": out.Opportunities})
}

func (h *Handler) trainingListOpportunities(c *gin.Context) {
	if !h.requireTraining(c) {
		return
	}
	out, err := h.svc.Training.ListOpportunities(middleware.Outgoing(c), &trainingpb.ListOpportunitiesRequest{BatchId: c.Param("batch_id")})
	if err != nil {
		grpcErr(c, err)
		return
	}
	response.OK(c, gin.H{"items": out.Opportunities})
}

func (h *Handler) trainingStartSession(c *gin.Context) {
	if !h.requireTraining(c) {
		return
	}
	out, err := h.svc.Training.StartSession(middleware.Outgoing(c), &trainingpb.StartSessionRequest{OpportunityId: c.Param("opportunity_id")})
	if err != nil {
		grpcErr(c, err)
		return
	}
	response.Created(c, gin.H{"session": out.Session})
}

func (h *Handler) trainingGetActiveSession(c *gin.Context) {
	if !h.requireTraining(c) {
		return
	}
	out, err := h.svc.Training.GetActiveSession(middleware.Outgoing(c), &trainingpb.GetActiveSessionRequest{})
	if err != nil {
		grpcErr(c, err)
		return
	}
	response.OK(c, gin.H{
		"session": out.Session, "batch_id": out.BatchId, "training_start_bar_index": out.TrainingStartBarIndex,
	})
}

func (h *Handler) trainingGetSession(c *gin.Context) {
	if !h.requireTraining(c) {
		return
	}
	out, err := h.svc.Training.GetSession(middleware.Outgoing(c), &trainingpb.GetSessionRequest{SessionId: c.Param("session_id")})
	if err != nil {
		grpcErr(c, err)
		return
	}
	response.OK(c, gin.H{"session": out.Session})
}

func (h *Handler) trainingListSessionBars(c *gin.Context) {
	if !h.requireTraining(c) {
		return
	}
	out, err := h.svc.Training.ListSessionBars(middleware.Outgoing(c), &trainingpb.ListSessionBarsRequest{
		SessionId:      c.Param("session_id"),
		BeforeBarIndex: queryInt32(c, "before_bar_index", 0),
		Limit:          queryInt32(c, "limit", 80),
	})
	if err != nil {
		grpcErr(c, err)
		return
	}
	response.OK(c, gin.H{"bars": out.Bars, "has_more": out.HasMore})
}

func (h *Handler) trainingAdvanceStage(c *gin.Context) {
	if !h.requireTraining(c) {
		return
	}
	out, err := h.svc.Training.AdvanceStage(middleware.Outgoing(c), &trainingpb.AdvanceStageRequest{SessionId: c.Param("session_id")})
	if err != nil {
		grpcErr(c, err)
		return
	}
	response.OK(c, gin.H{"session": out.Session, "result": out.Result})
}

func (h *Handler) trainingPlaceOrder(c *gin.Context) {
	if !h.requireTraining(c) {
		return
	}
	var req trainingOrderRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, errors.ErrInvalidParam)
		return
	}
	out, err := h.svc.Training.PlaceOrder(middleware.Outgoing(c), &trainingpb.PlaceOrderRequest{
		SessionId: c.Param("session_id"), Side: sideFromString(req.Side), OrderType: orderTypeFromString(req.OrderType),
		Price: req.Price, HandCount: req.HandCount, TimeInForce: tifFromString(req.TimeInForce), ClientOrderId: req.ClientOrderID,
	})
	if err != nil {
		grpcErr(c, err)
		return
	}
	response.Created(c, gin.H{"order": out.Order, "trade": out.Trade, "session": out.Session})
}

func (h *Handler) trainingCancelOrder(c *gin.Context) {
	if !h.requireTraining(c) {
		return
	}
	var req struct {
		SessionID string `json:"session_id" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, errors.ErrInvalidParam)
		return
	}
	out, err := h.svc.Training.CancelOrder(middleware.Outgoing(c), &trainingpb.CancelOrderRequest{SessionId: req.SessionID, OrderId: c.Param("order_id")})
	if err != nil {
		grpcErr(c, err)
		return
	}
	response.OK(c, gin.H{"order": out.Order, "session": out.Session})
}

func (h *Handler) trainingCompleteSession(c *gin.Context) {
	if !h.requireTraining(c) {
		return
	}
	out, err := h.svc.Training.CompleteSession(middleware.Outgoing(c), &trainingpb.CompleteSessionRequest{SessionId: c.Param("session_id")})
	if err != nil {
		grpcErr(c, err)
		return
	}
	response.OK(c, gin.H{"result": out.Result})
}

func (h *Handler) trainingGetResult(c *gin.Context) {
	if !h.requireTraining(c) {
		return
	}
	out, err := h.svc.Training.GetResult(middleware.Outgoing(c), &trainingpb.GetResultRequest{SessionId: c.Param("session_id")})
	if err != nil {
		grpcErr(c, err)
		return
	}
	response.OK(c, gin.H{"result": out.Result})
}

func (h *Handler) trainingGetReplay(c *gin.Context) {
	if !h.requireTraining(c) {
		return
	}
	out, err := h.svc.Training.GetReplay(middleware.Outgoing(c), &trainingpb.GetReplayRequest{SessionId: c.Param("session_id")})
	if err != nil {
		grpcErr(c, err)
		return
	}
	response.OK(c, gin.H{"session": out.Session, "bars": out.Bars, "orders": out.Orders, "trades": out.Trades, "snapshots": out.Snapshots, "result": out.Result})
}

func (h *Handler) trainingGetAccount(c *gin.Context) {
	if !h.requireTraining(c) {
		return
	}
	out, err := h.svc.Training.GetTrainingAccount(middleware.Outgoing(c), &trainingpb.GetTrainingAccountRequest{})
	if err != nil {
		grpcErr(c, err)
		return
	}
	response.OK(c, gin.H{"account": out.Account})
}

func (h *Handler) trainingResetAccount(c *gin.Context) {
	if !h.requireTraining(c) {
		return
	}
	out, err := h.svc.Training.ResetTrainingAccount(middleware.Outgoing(c), &trainingpb.ResetTrainingAccountRequest{})
	if err != nil {
		grpcErr(c, err)
		return
	}
	response.OK(c, gin.H{"account": out.Account})
}

func (h *Handler) trainingOverview(c *gin.Context) {
	if !h.requireTraining(c) {
		return
	}
	ctx := middleware.Outgoing(c)
	account, err := h.svc.Training.GetTrainingAccount(ctx, &trainingpb.GetTrainingAccountRequest{})
	if err != nil {
		grpcErr(c, err)
		return
	}
	records, err := h.svc.Training.ListTrainingRecords(ctx, &trainingpb.ListTrainingRecordsRequest{
		Page: &commonpb.PageRequest{Page: 1, PageSize: queryInt32(c, "limit", 100)},
	})
	if err != nil {
		grpcErr(c, err)
		return
	}
	stats := summarizeTrainingRecords(records.Records)
	response.OK(c, gin.H{
		"account":        account.Account,
		"recent_records": records.Records,
		"page":           records.Page,
		"summary":        stats,
	})
}

func (h *Handler) trainingListRecords(c *gin.Context) {
	if !h.requireTraining(c) {
		return
	}
	out, err := h.svc.Training.ListTrainingRecords(middleware.Outgoing(c), &trainingpb.ListTrainingRecordsRequest{
		Page:   &commonpb.PageRequest{Page: queryInt32(c, "page", 1), PageSize: queryInt32(c, "page_size", 20)},
		Symbol: c.Query("symbol"), StartDate: c.Query("start_date"), EndDate: c.Query("end_date"), OnlyWin: c.Query("only_win") == "true",
		SourceStrategyId: queryInt64(c, "source_strategy_id"), SourceVersionId: queryInt64(c, "source_version_id"),
	})
	if err != nil {
		grpcErr(c, err)
		return
	}
	response.OKWithMeta(c, gin.H{"items": out.Records}, out.Page)
}

func (h *Handler) trainingHeatmap(c *gin.Context) {
	if !h.requireTraining(c) {
		return
	}
	out, err := h.svc.Training.GetTrainingHeatmap(middleware.Outgoing(c), &trainingpb.GetTrainingHeatmapRequest{Limit: queryInt32(c, "limit", 100)})
	if err != nil {
		grpcErr(c, err)
		return
	}
	response.OK(c, gin.H{"items": out.Items})
}

func (h *Handler) requireTraining(c *gin.Context) bool {
	if _, ok := requireLogin(c); !ok {
		return false
	}
	if h.svc.Training == nil {
		response.Error(c, http.StatusServiceUnavailable, errors.New(50012, "training service not configured"))
		return false
	}
	return true
}

type trainingCreateRequest struct {
	Mode             string                   `json:"mode"`
	FormulaID        string                   `json:"formula_id"`
	FormulaProfile   string                   `json:"formula_profile"`
	Community        *communitySource         `json:"community_source"`
	FormulaText      string                   `json:"formula_text"`
	Market           string                   `json:"market"`
	Exchange         string                   `json:"exchange"`
	SelectedDate     string                   `json:"selected_date"`
	AdjustmentType   string                   `json:"adjustment_type"`
	BarCount         int                      `json:"bar_count"`
	FilterConfig     *trainingpb.FilterConfig `json:"filter_config"`
	FeeConfig        *trainingpb.FeeConfig    `json:"fee_config"`
	OrderConfig      trainingOrderConfigJSON  `json:"order_config"`
	MarginConfig     *trainingpb.MarginConfig `json:"margin_config"`
	ClientRequestID  string                   `json:"client_request_id"`
	SourceStrategyID int64                    `json:"source_strategy_id"`
	SourceVersionID  int64                    `json:"source_version_id"`
}

type trainingOrderConfigJSON struct {
	EnableLimitOrder         bool   `json:"enable_limit_order"`
	DefaultTimeInForce       string `json:"default_time_in_force"`
	EnableTakeProfitStopLoss bool   `json:"enable_take_profit_stop_loss"`
}

func (c trainingOrderConfigJSON) toProto() *trainingpb.OrderConfig {
	return &trainingpb.OrderConfig{
		EnableLimitOrder:         c.EnableLimitOrder,
		DefaultTimeInForce:       tifFromString(c.DefaultTimeInForce),
		EnableTakeProfitStopLoss: c.EnableTakeProfitStopLoss,
	}
}

type trainingOrderRequest struct {
	Side          string  `json:"side" binding:"required"`
	OrderType     string  `json:"order_type"`
	Price         float64 `json:"price"`
	HandCount     int64   `json:"hand_count" binding:"required"`
	TimeInForce   string  `json:"time_in_force"`
	ClientOrderID string  `json:"client_order_id"`
}

func summarizeTrainingRecords(records []*trainingpb.TrainingResult) gin.H {
	count := len(records)
	if count == 0 {
		return gin.H{
			"sample_count":     0,
			"win_count":        0,
			"win_rate":         0,
			"total_profit":     0,
			"avg_return":       0,
			"avg_holding_days": 0,
			"avg_trade_count":  0,
			"max_drawdown":     0,
			"best_record":      nil,
			"worst_record":     nil,
		}
	}
	var (
		wins          int
		totalProfit   float64
		totalReturn   float64
		totalHoldDays int64
		totalTrades   int64
		maxDrawdown   float64
		bestRecord    *trainingpb.TrainingResult
		worstRecord   *trainingpb.TrainingResult
	)
	for _, record := range records {
		if record == nil {
			continue
		}
		if record.IsWin {
			wins++
		}
		totalProfit += record.ProfitAmount
		totalReturn += record.ReturnRate
		totalHoldDays += record.HoldingDays
		totalTrades += record.TradeCount
		maxDrawdown = math.Max(maxDrawdown, record.MaxDrawdown)
		if bestRecord == nil || record.ProfitAmount > bestRecord.ProfitAmount {
			bestRecord = record
		}
		if worstRecord == nil || record.ProfitAmount < worstRecord.ProfitAmount {
			worstRecord = record
		}
	}
	return gin.H{
		"sample_count":     count,
		"win_count":        wins,
		"win_rate":         float64(wins) / float64(count),
		"total_profit":     totalProfit,
		"avg_return":       totalReturn / float64(count),
		"avg_holding_days": float64(totalHoldDays) / float64(count),
		"avg_trade_count":  float64(totalTrades) / float64(count),
		"max_drawdown":     maxDrawdown,
		"best_record":      bestRecord,
		"worst_record":     worstRecord,
	}
}

func modeFromString(raw string) trainingpb.TrainingMode {
	if raw == "SPECIFIED_DATE" {
		return trainingpb.TrainingMode_SPECIFIED_DATE
	}
	return trainingpb.TrainingMode_BLIND_RANDOM
}

func sideFromString(raw string) trainingpb.OrderSide {
	if raw == "SELL" {
		return trainingpb.OrderSide_SELL
	}
	return trainingpb.OrderSide_BUY
}

func orderTypeFromString(raw string) trainingpb.OrderType {
	switch raw {
	case "LIMIT":
		return trainingpb.OrderType_LIMIT
	case "TAKE_PROFIT":
		return trainingpb.OrderType_TAKE_PROFIT
	case "STOP_LOSS":
		return trainingpb.OrderType_STOP_LOSS
	default:
		return trainingpb.OrderType_MARKET
	}
}

func tifFromString(raw string) trainingpb.TimeInForce {
	switch raw {
	case "STAGE":
		return trainingpb.TimeInForce_STAGE
	case "GTC":
		return trainingpb.TimeInForce_GTC
	default:
		return trainingpb.TimeInForce_DAY
	}
}

func queryInt32(c *gin.Context, key string, def int32) int32 {
	raw := c.Query(key)
	if raw == "" {
		return def
	}
	n, err := strconv.ParseInt(raw, 10, 32)
	if err != nil || n <= 0 {
		return def
	}
	return int32(n)
}
