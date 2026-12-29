package handler

import (
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/agoXQ/QuantLab/app/market/pb"
	apperrors "github.com/agoXQ/QuantLab/pkg/errors"
	"github.com/agoXQ/QuantLab/pkg/response"
	"github.com/gin-gonic/gin"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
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
		out, err := client.Intraday(c.Request.Context(), &pb.DashboardSymbolRequest{Code: c.Param("code"), Date: c.Query("date")})
		return quoteResult(c, out, err, "intraday")
	}))
	m.GET("/quotes/:code/series", dashboard(func(c *gin.Context, client pb.MarketDashboardServiceClient) (*structpb.Struct, error) {
		q, ok := stockQuery(c, "period", "adjustment", "to", "limit", "before", "version", "effective_to", "anchor_date")
		if !ok {
			return nil, status.Error(codes.InvalidArgument, "无效的行情查询参数")
		}
		req := &pb.StockSeriesRequest{Code: c.Param("code"), Period: q.Get("period"), Adjustment: q.Get("adjustment"), To: q.Get("to"),
			Before: q.Get("before"), Version: q.Get("version"), EffectiveTo: q.Get("effective_to"), AnchorDate: q.Get("anchor_date")}
		if q.Has("limit") {
			n, err := strconv.ParseInt(q.Get("limit"), 10, 32)
			if err != nil || n < 1 || n > 240 {
				return nil, status.Error(codes.InvalidArgument, "周期数量须为 1 到 240")
			}
			limit := int32(n)
			req.Limit = &limit
		}
		out, err := client.StockSeries(c.Request.Context(), req)
		return quoteResult(c, out, err, "series")
	}))
	m.GET("/quotes/:code/intraday-sessions", dashboard(func(c *gin.Context, client pb.MarketDashboardServiceClient) (*structpb.Struct, error) {
		q, ok := stockQuery(c, "to")
		if !ok {
			return nil, status.Error(codes.InvalidArgument, "无效的日历参数")
		}
		out, err := client.IntradaySessions(c.Request.Context(), &pb.IntradaySessionsRequest{Code: c.Param("code"), To: q.Get("to")})
		return quoteResult(c, out, err, "sessions")
	}))
	m.GET("/quotes/:code/history", history(false))
	m.GET("/quotes/:code/chart-context", h.chartContext)
	m.GET("/etfs/:code/history", history(true))
}

func stockQuery(c *gin.Context, allowed ...string) (url.Values, bool) {
	q, err := url.ParseQuery(c.Request.URL.RawQuery)
	if err != nil {
		return nil, false
	}
	for k, v := range q {
		if len(v) != 1 || v[0] == "" || !slices.Contains(allowed, k) {
			return nil, false
		}
	}
	return q, true
}

// Market reasons are only meaningful for the endpoint and status that
// defined them. All other errors retain the gateway's existing mapping.
func quoteResult(c *gin.Context, out *structpb.Struct, err error, endpoint string) (*structpb.Struct, error) {
	if err == nil {
		return out, nil
	}
	st := status.Convert(err)
	if st.Code() == codes.Unimplemented {
		return nil, status.Error(codes.Unavailable, "行情服务暂不支持此查询")
	}
	for _, d := range st.Details() {
		info, ok := d.(*errdetails.ErrorInfo)
		if !ok || info.Domain != "market.quantlab" {
			continue
		}
		var httpStatus, code int
		switch {
		case endpoint == "series" && st.Code() == codes.AlreadyExists && info.Reason == "SERIES_CHANGED":
			httpStatus, code = http.StatusConflict, apperrors.ErrDuplicateOperation.Code
		case endpoint == "series" && st.Code() == codes.FailedPrecondition && (info.Reason == "FACTOR_UNAVAILABLE" || info.Reason == "SERIES_GAP"):
			httpStatus, code = http.StatusUnprocessableEntity, apperrors.ErrInvalidParam.Code
		case endpoint == "sessions" && st.Code() == codes.Unavailable && info.Reason == "CALENDAR_UNAVAILABLE":
			httpStatus, code = http.StatusServiceUnavailable, 50006
		case (endpoint == "intraday" || endpoint == "sessions") && st.Code() == codes.ResourceExhausted && (info.Reason == "CHART_RATE_LIMITED" || info.Reason == "CHART_BUDGET_EXHAUSTED"):
			httpStatus, code = http.StatusTooManyRequests, apperrors.ErrQuotaExceeded.Code
		default:
			continue
		}
		response.ErrorWithReason(c, httpStatus, apperrors.New(code, st.Message()), info.Reason)
		return nil, nil
	}
	return nil, err
}
