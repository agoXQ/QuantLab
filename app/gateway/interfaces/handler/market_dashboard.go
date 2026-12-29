package handler

import (
	"strconv"
	"strings"

	"github.com/agoXQ/QuantLab/app/market/pb"
	"github.com/agoXQ/QuantLab/pkg/response"
	"github.com/gin-gonic/gin"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/structpb"
)

func (h *Handler) registerMarketDashboards(m *gin.RouterGroup) {
	m.POST("/breadth", h.breadth(false))
	m.POST("/breadth/details", h.breadth(true))
	dashboard := func(fn func(*gin.Context, pb.MarketDashboardServiceClient) (*structpb.Struct, error)) gin.HandlerFunc {
		return func(c *gin.Context) {
			if h.svc.MarketDashboard == nil {
				grpcErr(c, status.Error(codes.Unavailable, "market dashboard unavailable"))
				return
			}
			result, err := fn(c, h.svc.MarketDashboard)
			if err != nil {
				grpcErr(c, err)
				return
			}
			if result != nil {
				response.OK(c, result.AsMap())
			}
		}
	}
	m.GET("/funds", dashboard(func(c *gin.Context, client pb.MarketDashboardServiceClient) (*structpb.Struct, error) {
		return client.Funds(c.Request.Context(), &pb.DashboardDateRequest{Date: c.Query("date")})
	}))
	m.GET("/funds/rankings", dashboard(func(c *gin.Context, client pb.MarketDashboardServiceClient) (*structpb.Struct, error) {
		page, err := strconv.ParseInt(c.DefaultQuery("page", "1"), 10, 32)
		if err != nil || page < 1 {
			return nil, status.Error(codes.InvalidArgument, "invalid ranking page")
		}
		return client.FundRankings(c.Request.Context(), &pb.DashboardFundRankingsRequest{
			Date: c.Query("date"), Category: c.Query("category"),
			Direction: c.Query("direction"), Page: int32(page),
		})
	}))
	m.GET("/overview", dashboard(func(c *gin.Context, client pb.MarketDashboardServiceClient) (*structpb.Struct, error) {
		return client.Overview(c.Request.Context(), &pb.DashboardDateRequest{Date: c.Query("date")})
	}))
	m.GET("/turnover", dashboard(func(c *gin.Context, client pb.MarketDashboardServiceClient) (*structpb.Struct, error) {
		page, err := strconv.ParseInt(c.DefaultQuery("page", "1"), 10, 32)
		if err != nil || page < 1 || page > 1000 {
			return nil, status.Error(codes.InvalidArgument, "invalid ranking page")
		}
		return client.Turnover(c.Request.Context(), &pb.DashboardTurnoverRequest{Date: c.Query("date"), Page: int32(page)})
	}))
	m.GET("/quotes", dashboard(func(c *gin.Context, client pb.MarketDashboardServiceClient) (*structpb.Struct, error) {
		return client.Quotes(c.Request.Context(), &pb.DashboardQuotesRequest{Date: c.Query("date"), Codes: strings.Split(c.Query("codes"), ",")})
	}))
	m.GET("/quotes/:code", dashboard(func(c *gin.Context, client pb.MarketDashboardServiceClient) (*structpb.Struct, error) {
		return client.Quotes(c.Request.Context(), &pb.DashboardQuotesRequest{Date: c.Query("date"), Codes: []string{c.Param("code")}})
	}))
	m.GET("/predictions/:id", dashboard(func(c *gin.Context, client pb.MarketDashboardServiceClient) (*structpb.Struct, error) {
		id, ok := parseID(c, "id")
		if !ok {
			return nil, nil
		}
		return client.GetForecast(c.Request.Context(), &pb.DashboardForecastRequest{Id: id})
	}))
	h.registerStockPredictions(m)
	m.GET("/sectors", dashboard(func(c *gin.Context, client pb.MarketDashboardServiceClient) (*structpb.Struct, error) {
		return client.Sectors(c.Request.Context(), &pb.DashboardDateRequest{Date: c.Query("date")})
	}))
	m.GET("/sectors/:code", dashboard(func(c *gin.Context, client pb.MarketDashboardServiceClient) (*structpb.Struct, error) {
		return client.Sector(c.Request.Context(), &pb.DashboardSymbolRequest{Date: c.Query("date"), Code: c.Param("code")})
	}))
	m.GET("/etfs", dashboard(func(c *gin.Context, client pb.MarketDashboardServiceClient) (*structpb.Struct, error) {
		return client.ETFs(c.Request.Context(), &pb.DashboardETFRequest{Date: c.Query("date"), IndexCode: c.Query("index_code")})
	}))
	history := func(etf bool) gin.HandlerFunc {
		return dashboard(func(c *gin.Context, client pb.MarketDashboardServiceClient) (*structpb.Struct, error) {
			return client.History(c.Request.Context(), &pb.DashboardSymbolRequest{
				Code: c.Param("code"), StartDate: c.Query("from"), Date: c.Query("to"), Limit: queryLimitWithMax(c, 240, 2000), Etf: etf, Chart: c.Query("chart") == "true",
			})
		})
	}
	m.GET("/quotes/:code/intraday", dashboard(func(c *gin.Context, client pb.MarketDashboardServiceClient) (*structpb.Struct, error) {
		return client.Intraday(c.Request.Context(), &pb.DashboardSymbolRequest{Code: c.Param("code"), Date: c.Query("date")})
	}))
	m.GET("/quotes/:code/history", history(false))
	m.GET("/quotes/:code/chart-context", h.chartContext)
	m.GET("/etfs/:code/history", history(true))
}
