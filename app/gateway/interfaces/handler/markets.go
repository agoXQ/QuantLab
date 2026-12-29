package handler

import (
	"net/url"
	"sort"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	commonpb "github.com/agoXQ/QuantLab/api/common/v1"
	marketpb "github.com/agoXQ/QuantLab/app/market/pb"
	"github.com/agoXQ/QuantLab/pkg/response"
)

// registerMarkets mounts /api/v1/markets. Market data is read-only and
// public so the frontend can render charts without auth.
func (h *Handler) registerMarkets(rg *gin.RouterGroup) {
	m := rg.Group("/markets")
	m.GET("/securities/:stock_code", h.marketGetSecurity)
	m.GET("/securities", h.marketListSecurities)
	m.GET("/exchanges", h.marketListExchanges)
	m.GET("/industries", h.marketListIndustries)
	m.GET("/bars", h.marketGetBars)
	m.GET("/pattern-bars", h.patternRequest)
	m.POST("/pattern-screen", h.patternRequest)
	m.GET("/financials", h.marketGetFinancials)
	m.GET("/factors", h.marketGetFactors)
	m.GET("/index", h.marketGetIndex)
	m.GET("/calendar", h.marketGetCalendar)
	m.GET("/versions", h.marketGetVersions)
	h.registerMarketDashboards(m)
}

func (h *Handler) marketGetSecurity(c *gin.Context) {
	code := c.Param("stock_code")
	out, err := h.svc.Market.GetSecurity(c.Request.Context(), &marketpb.GetSecurityRequest{StockCode: code})
	if err != nil {
		grpcErr(c, err)
		return
	}
	response.OK(c, gin.H{"security": out.Security})
}

func (h *Handler) marketListSecurities(c *gin.Context) {
	params := c.Request.URL.Query()
	req := &marketpb.ListSecuritiesRequest{Keyword: c.Query("keyword")}
	if params.Has("anchor_code") || params.Has("step") {
		locate, err := parseSecurityLocate(params)
		if err != nil {
			grpcErr(c, err)
			return
		}
		req.Locate = locate
	} else if params.Has("page") || params.Has("page_size") {
		page, errPage := strconv.ParseUint(params.Get("page"), 10, 31)
		size, errSize := strconv.ParseUint(params.Get("page_size"), 10, 31)
		if len(params["page"]) != 1 || len(params["page_size"]) != 1 || params.Has("cursor") || params.Has("limit") ||
			errPage != nil || errSize != nil || page == 0 || size == 0 || size > 500 {
			grpcErr(c, status.Error(codes.InvalidArgument, "invalid securities pagination"))
			return
		}
		req.Pagination = &commonpb.PageRequest{Page: int32(page), PageSize: int32(size)}
	} else {
		req.Cursor = &commonpb.Cursor{NextCursor: queryCursor(c)}
		req.Limit = queryLimit(c)
	}
	// Legacy cursor requests have always ignored exchange.
	paged := req.Pagination != nil || req.Locate != nil
	if paged && params.Has("exchange") {
		exchange := params.Get("exchange")
		if len(params["exchange"]) != 1 || (exchange != "SSE" && exchange != "SZSE" && exchange != "BSE") {
			grpcErr(c, status.Error(codes.InvalidArgument, "invalid securities exchange"))
			return
		}
		req.Exchange = &exchange
	}
	out, err := h.svc.Market.ListSecurities(c.Request.Context(), req)
	if err != nil {
		grpcErr(c, err)
		return
	}
	if paged {
		if !validSecurityExchange(req.GetExchange(), out) {
			grpcErr(c, status.Error(codes.Unavailable, "securities exchange filter unavailable"))
			return
		}
		meta := out.GetPagination()
		if req.Locate != nil && !validSecurityLocation(req.Locate, out) {
			grpcErr(c, status.Error(codes.Unavailable, "securities location unavailable"))
			return
		}
		if p := req.Pagination; p != nil && (meta == nil || meta.Page != p.Page || meta.PageSize != p.PageSize || meta.Total < 0) {
			grpcErr(c, status.Error(codes.Unavailable, "securities pagination unavailable"))
			return
		}
		items := out.Securities
		if items == nil {
			items = []*marketpb.Security{}
		}
		data := gin.H{"items": items, "total": meta.Total, "page": meta.Page, "page_size": meta.PageSize}
		if out.AppliedExchange != "" {
			data["applied_exchange"] = out.AppliedExchange
		}
		if req.Locate != nil {
			l := out.Location
			data["location"] = gin.H{"status": l.Status, "anchor_position": l.AnchorPosition, "position": l.Position}
		}
		response.OK(c, data)
		return
	}
	response.OKWithMeta(c, gin.H{"items": out.Securities}, out.Cursor)
}

// Rows alone cannot prove the filter was applied: an old Market may
// return an empty page or a page whose stocks all happen to match.
func validSecurityExchange(exchange string, out *marketpb.ListSecuritiesResponse) bool {
	if out.GetAppliedExchange() != exchange {
		return false
	}
	if exchange != "" {
		for _, row := range out.GetSecurities() {
			if row.GetExchange() != exchange {
				return false
			}
		}
	}
	return true
}

func parseSecurityLocate(params url.Values) (*marketpb.SecurityLocate, error) {
	anchor := strings.ToUpper(strings.TrimSpace(params.Get("anchor_code")))
	size, err := strconv.ParseUint(params.Get("page_size"), 10, 31)
	if err != nil || size < 1 || size > 500 || anchor == "" || len(params["anchor_code"]) != 1 || len(params["page_size"]) != 1 ||
		len(params["keyword"]) > 1 || len(params["step"]) > 1 || params.Has("page") || params.Has("cursor") || params.Has("limit") {
		return nil, status.Error(codes.InvalidArgument, "invalid securities location")
	}
	var step int64
	if params.Has("step") {
		step, err = strconv.ParseInt(params.Get("step"), 10, 32)
		if err != nil || step < -1 || step > 1 {
			return nil, status.Error(codes.InvalidArgument, "invalid securities step")
		}
	}
	return &marketpb.SecurityLocate{AnchorCode: anchor, Step: int32(step), PageSize: int32(size)}, nil
}

// Never expose a legacy cursor response or an inconsistent target as a location.
func validSecurityLocation(l *marketpb.SecurityLocate, out *marketpb.ListSecuritiesResponse) bool {
	p, loc := out.GetPagination(), out.GetLocation()
	if p == nil || loc == nil || out.Cursor != nil || p.Total < 0 || p.PageSize != l.PageSize {
		return false
	}
	anchor, pos := loc.AnchorPosition, loc.Position
	if loc.Status == "missing" {
		if anchor != 0 || pos != 0 || p.Page != 1 {
			return false
		}
	} else {
		if anchor < 1 || anchor > p.Total || pos < 1 || pos > p.Total || p.Page != (pos-1)/p.PageSize+1 {
			return false
		}
		boundary := anchor == 1 && l.Step < 0 || anchor == p.Total && l.Step > 0
		if boundary {
			if loc.Status != "boundary" || pos != anchor {
				return false
			}
		} else if loc.Status != "found" || pos != anchor+l.Step {
			return false
		}
	}
	start := (p.Page - 1) * p.PageSize
	if len(out.Securities) != int(min(p.Total-start, p.PageSize)) {
		return false
	}
	seen := make(map[string]bool, len(out.Securities))
	for i, row := range out.Securities {
		code := row.GetStockCode()
		if strings.TrimSpace(code) == "" || seen[code] || (code == l.AnchorCode) != (start+int32(i)+1 == anchor) {
			return false
		}
		seen[code] = true
	}
	return true
}

func (h *Handler) marketListIndustries(c *gin.Context) {
	h.marketListSecurityAttribute(c, func(sec *marketpb.Security) string { return sec.Industry })
}

func (h *Handler) marketListExchanges(c *gin.Context) {
	h.marketListSecurityAttribute(c, func(sec *marketpb.Security) string { return sec.Exchange })
}

func (h *Handler) marketListSecurityAttribute(c *gin.Context, pick func(*marketpb.Security) string) {
	seen := make(map[string]struct{})
	cursor := ""
	for page := 0; page < 100; page++ {
		out, err := h.svc.Market.ListSecurities(c.Request.Context(), &marketpb.ListSecuritiesRequest{
			Cursor: &commonpb.Cursor{NextCursor: cursor}, Limit: 100,
		})
		if err != nil {
			grpcErr(c, err)
			return
		}
		for _, sec := range out.Securities {
			if sec == nil {
				continue
			}
			value := pick(sec)
			if value == "" {
				continue
			}
			seen[value] = struct{}{}
		}
		if out.Cursor == nil || !out.Cursor.HasMore || out.Cursor.NextCursor == "" {
			break
		}
		cursor = out.Cursor.NextCursor
	}
	items := make([]string, 0, len(seen))
	for industry := range seen {
		items = append(items, industry)
	}
	sort.Strings(items)
	response.OK(c, gin.H{"items": items})
}

func (h *Handler) marketGetBars(c *gin.Context) {
	out, err := h.svc.Market.GetBars(c.Request.Context(), &marketpb.GetBarsRequest{
		StockCode:  c.Query("stock_code"),
		StartDate:  c.Query("start_date"),
		EndDate:    c.Query("end_date"),
		Period:     c.Query("period"),
		Adjustment: c.Query("adjustment"),
		Cursor:     &commonpb.Cursor{NextCursor: queryCursor(c)},
		Limit:      queryLimitWithMax(c, 1000, 10000),
	})
	if err != nil {
		grpcErr(c, err)
		return
	}
	response.OKWithMeta(c, gin.H{"items": out.Bars}, out.Cursor)
}

func (h *Handler) marketGetFinancials(c *gin.Context) {
	out, err := h.svc.Market.GetFinancials(c.Request.Context(), &marketpb.GetFinancialsRequest{
		StockCode:  c.Query("stock_code"),
		ReportType: c.Query("report_type"),
		Cursor:     &commonpb.Cursor{NextCursor: queryCursor(c)},
		Limit:      queryLimit(c),
	})
	if err != nil {
		grpcErr(c, err)
		return
	}
	response.OKWithMeta(c, gin.H{"items": out.Statements}, out.Cursor)
}

func (h *Handler) marketGetFactors(c *gin.Context) {
	out, err := h.svc.Market.GetFactors(c.Request.Context(), &marketpb.GetFactorsRequest{
		StockCode: c.Query("stock_code"),
		StartDate: c.Query("start_date"),
		EndDate:   c.Query("end_date"),
		Cursor:    &commonpb.Cursor{NextCursor: queryCursor(c)},
		Limit:     queryLimitWithMax(c, 1000, 10000),
	})
	if err != nil {
		grpcErr(c, err)
		return
	}
	response.OKWithMeta(c, gin.H{"items": out.Factors}, out.Cursor)
}

func (h *Handler) marketGetIndex(c *gin.Context) {
	out, err := h.svc.Market.GetIndex(c.Request.Context(), &marketpb.GetIndexRequest{
		IndexCode: c.Query("index_code"),
		StartDate: c.Query("start_date"),
		EndDate:   c.Query("end_date"),
	})
	if err != nil {
		grpcErr(c, err)
		return
	}
	response.OK(c, gin.H{"items": out.Bars})
}

func (h *Handler) marketGetCalendar(c *gin.Context) {
	out, err := h.svc.Market.GetCalendar(c.Request.Context(), &marketpb.GetCalendarRequest{
		StartDate: c.Query("start_date"),
		EndDate:   c.Query("end_date"),
	})
	if err != nil {
		grpcErr(c, err)
		return
	}
	response.OK(c, gin.H{"items": out.Days})
}

func (h *Handler) marketGetVersions(c *gin.Context) {
	out, err := h.svc.Market.GetVersions(c.Request.Context(), &marketpb.GetVersionsRequest{})
	if err != nil {
		grpcErr(c, err)
		return
	}
	response.OK(c, gin.H{"items": out.Versions})
}

// guard against unused import if http ever drops out.
