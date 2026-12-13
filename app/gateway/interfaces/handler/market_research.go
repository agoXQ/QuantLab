package handler

import (
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"strconv"
	"strings"

	"github.com/agoXQ/QuantLab/app/gateway/interfaces/middleware"
	"github.com/agoXQ/QuantLab/app/market/pb"
	strategypb "github.com/agoXQ/QuantLab/app/strategy/pb"
	"github.com/agoXQ/QuantLab/pkg/errors"
	"github.com/agoXQ/QuantLab/pkg/formulaprofile"
	"github.com/agoXQ/QuantLab/pkg/response"
	"github.com/gin-gonic/gin"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/structpb"
)

func (h *Handler) registerMarketResearch(rg *gin.RouterGroup) {
	research := rg.Group("/watchlist")
	research.GET("", h.researchRoute(func(c *gin.Context, _ int64, client pb.MarketResearchServiceClient) (*structpb.Struct, error) {
		horizon, err := strconv.ParseInt(c.DefaultQuery("horizon", "10"), 10, 32)
		if err != nil || horizon < 1 || horizon > 250 {
			return nil, status.Error(codes.InvalidArgument, "观察期须为 1 至 250 个交易日")
		}
		return client.Watchlist(middleware.Outgoing(c), &pb.DashboardWatchlistRequest{Date: c.Query("date"), Horizon: int32(horizon)})
	}))
	research.POST("/items", h.researchRoute(func(c *gin.Context, _ int64, client pb.MarketResearchServiceClient) (*structpb.Struct, error) {
		body := new(pb.DashboardAddStocksRequest)
		if !bindResearch(c, body) {
			return nil, status.Error(codes.InvalidArgument, "自选列表格式无效")
		}
		return client.AddWatchStocks(middleware.Outgoing(c), body)
	}))
	research.DELETE("/items/:code", h.researchRoute(func(c *gin.Context, _ int64, client pb.MarketResearchServiceClient) (*structpb.Struct, error) {
		return client.RemoveWatchStock(middleware.Outgoing(c), &pb.DashboardResearchStock{StockCode: c.Param("code")})
	}))

	signals := rg.Group("/strategies/:id/signals")
	signals.GET("", h.signalRead(false))
	signals.GET("/results", h.signalRead(true))
	signals.POST("", h.researchRoute(func(c *gin.Context, user int64, client pb.MarketResearchServiceClient) (*structpb.Struct, error) {
		id, ok := parseID(c, "id")
		if !ok {
			return nil, nil
		}
		if err := h.checkSignalOwner(c, user, id); err != nil {
			return nil, err
		}
		var req struct {
			VersionID      int64                        `json:"version_id"`
			TradeDate      string                       `json:"trade_date"`
			FormulaHash    string                       `json:"formula_hash"`
			DataVersion    string                       `json:"data_version"`
			UniverseSize   int32                        `json:"universe_size"`
			UniverseFilter map[string]any               `json:"universe_filter"`
			Items          []*pb.DashboardResearchStock `json:"items"`
		}
		if !bindResearch(c, &req) || req.VersionID <= 0 {
			return nil, status.Error(codes.InvalidArgument, "选股批次格式无效")
		}
		ctx := middleware.Outgoing(c)
		version, err := h.svc.Strategy.GetVersion(ctx, &strategypb.GetVersionRequest{VersionId: req.VersionID})
		if err != nil {
			return nil, err
		}
		savedVersion := version.GetVersion()
		formula := strings.TrimSpace(savedVersion.GetFormulaText())
		profileContext, profileErr := formulaprofile.With(ctx, savedVersion.GetFormulaProfile())
		if profileErr != nil {
			return nil, status.Error(codes.FailedPrecondition, "策略版本公式口径无效")
		}
		hash := sha256.Sum256([]byte(formulaprofile.HashInput(profileContext, formula)))
		if savedVersion.GetStrategyId() != id || formula == "" || req.FormulaHash != hex.EncodeToString(hash[:]) {
			return nil, status.Error(codes.FailedPrecondition, "当前结果与该策略版本的原公式不一致，请从该版本重新选股")
		}
		filter, err := structpb.NewStruct(req.UniverseFilter)
		if err != nil {
			return nil, status.Error(codes.InvalidArgument, "股票池条件格式无效")
		}
		return client.SaveSignals(ctx, &pb.DashboardSignalBatchRequest{
			StrategyId: id, VersionId: req.VersionID, TradeDate: req.TradeDate, FormulaHash: req.FormulaHash,
			DataVersion: req.DataVersion, UniverseSize: req.UniverseSize, Items: req.Items, UniverseFilter: filter,
		})
	}))
}

func bindResearch(c *gin.Context, target any) bool {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 512<<10)
	return c.ShouldBindJSON(target) == nil
}

func (h *Handler) researchRoute(fn func(*gin.Context, int64, pb.MarketResearchServiceClient) (*structpb.Struct, error)) gin.HandlerFunc {
	return func(c *gin.Context) {
		user, ok := requireLogin(c)
		if !ok {
			return
		}
		if h.svc.MarketResearch == nil {
			response.Error(c, http.StatusServiceUnavailable, errors.New(50006, "自选与信号跟踪暂不可用"))
			return
		}
		result, err := fn(c, user, h.svc.MarketResearch)
		if err != nil {
			grpcErr(c, err)
			return
		}
		if result != nil {
			response.OK(c, result.AsMap())
		}
	}
}

func (h *Handler) checkSignalOwner(c *gin.Context, user, strategy int64) error {
	if h.svc.Strategy == nil {
		return status.Error(codes.Unavailable, "策略服务暂不可用")
	}
	info, err := h.svc.Strategy.GetStrategy(middleware.Outgoing(c), &strategypb.GetStrategyRequest{StrategyId: strategy})
	if err != nil {
		return err
	}
	if info.GetStrategy().GetAuthorId() != user {
		return status.Error(codes.PermissionDenied, "只有策略所有者可以查看和保存跟踪记录")
	}
	return nil
}

func (h *Handler) signalRead(results bool) gin.HandlerFunc {
	return h.researchRoute(func(c *gin.Context, user int64, client pb.MarketResearchServiceClient) (*structpb.Struct, error) {
		id, ok := parseID(c, "id")
		if !ok {
			return nil, nil
		}
		if err := h.checkSignalOwner(c, user, id); err != nil {
			return nil, err
		}
		query := &pb.DashboardSignalQuery{StrategyId: id, VersionId: queryInt64(c, "version_id"), BatchId: queryInt64(c, "batch_id")}
		if results {
			return client.SignalResults(middleware.Outgoing(c), query)
		}
		return client.SignalBatches(middleware.Outgoing(c), query)
	})
}
