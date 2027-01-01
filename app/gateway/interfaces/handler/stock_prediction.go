package handler

import (
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"

	domContent "github.com/agoXQ/QuantLab/app/community/domain/content"
	communitypb "github.com/agoXQ/QuantLab/app/community/pb"
	"github.com/agoXQ/QuantLab/app/gateway/interfaces/middleware"
	"github.com/agoXQ/QuantLab/app/market/pb"
	"github.com/agoXQ/QuantLab/pkg/response"
	"github.com/gin-gonic/gin"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

var stockPredictionLabels = map[string]string{"up": "看涨", "down": "看跌"}

func (h *Handler) registerStockPredictions(m *gin.RouterGroup) {
	m.GET("/quotes/:code/prediction/daily-poll", h.dailyPoll)
	m.POST("/quotes/:code/prediction/daily-poll", h.dailyPoll)
	m.GET("/quotes/:code/prediction/poll", h.stockPredictionPoll)
	m.POST("/quotes/:code/prediction/poll", h.stockPredictionPoll)
	m.POST("/quotes/:code/prediction/share", h.publishStockPrediction)
}

func (h *Handler) stockPredictionPoll(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	if _, ok := requireLogin(c); !ok {
		return
	}
	if h.svc.MarketDashboard == nil {
		grpcErr(c, status.Error(codes.Unavailable, "个股投票暂不可用"))
		return
	}
	req := &pb.StockPredictionPollRequest{Code: c.Param("code")}
	if c.Request.Method == "POST" {
		var body struct {
			Direction string `json:"direction" binding:"required,oneof=up down"`
		}
		if err := c.ShouldBindJSON(&body); err != nil {
			grpcErr(c, status.Error(codes.InvalidArgument, "请选择看涨或看跌"))
			return
		}
		req.Direction = body.Direction
	}
	out, err := h.svc.MarketDashboard.StockPredictionPoll(middleware.Outgoing(c), req)
	if err != nil {
		boardError(c, err)
		return
	}
	response.OK(c, out.AsMap())
}

func (h *Handler) publishStockPrediction(c *gin.Context) {
	if _, ok := requireLogin(c); !ok {
		return
	}
	var req struct {
		VoteDate string `json:"vote_date" binding:"required,datetime=2006-01-02"`
		Reason   string `json:"reason"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		grpcErr(c, status.Error(codes.InvalidArgument, "投票日期无效"))
		return
	}
	reason := strings.TrimSpace(req.Reason)
	if utf8.RuneCountInString(reason) > 400 {
		grpcErr(c, status.Error(codes.InvalidArgument, "预测理由最多 400 字"))
		return
	}
	if h.svc.MarketDashboard == nil || h.svc.Community == nil {
		grpcErr(c, status.Error(codes.Unavailable, "预测发布暂不可用"))
		return
	}
	ctx := middleware.Outgoing(c)
	stock, err := h.svc.MarketDashboard.StockPredictionPoll(ctx, &pb.StockPredictionPollRequest{Code: c.Param("code")})
	if err != nil {
		boardError(c, err)
		return
	}
	fields := stock.GetFields()
	code, name := fields["code"].GetStringValue(), fields["name"].GetStringValue()
	day, direction := fields["vote_date"].GetStringValue(), fields["direction"].GetStringValue()
	if day != req.VoteDate || stockPredictionLabels[direction] == "" {
		grpcErr(c, status.Error(codes.FailedPrecondition, "请先完成今日投票"))
		return
	}
	// Store the date and six-digit symbol together so each daily vote has its own post identity.
	objectID, err := strconv.ParseInt(strings.ReplaceAll(day, "-", "")+code, 10, 64)
	if err != nil || len(code) != 6 {
		grpcErr(c, status.Error(codes.Internal, "股票资料无效"))
		return
	}
	summary := fmt.Sprintf("我在 %s 的走势投票中选择了%s。", day, stockPredictionLabels[direction])
	if reason != "" {
		summary += "\n\n" + reason
	}
	out, err := h.svc.Community.CreateContent(ctx, &communitypb.CreateContentRequest{
		ContentType: domContent.StockPredictionType, ObjectId: objectID,
		Title:   fmt.Sprintf("%s（%s）· 未来 5 个交易日%s", name, code, stockPredictionLabels[direction]),
		Summary: summary, ExtraJson: domContent.Extra{V: 1, Stock: &domContent.StockShare{Code: code, Date: day, Name: name, Direction: direction, Reason: reason}}.Encode(),
	})
	if err != nil {
		boardError(c, err)
		return
	}
	response.Created(c, gin.H{"content_id": out.GetContentId()})
}
