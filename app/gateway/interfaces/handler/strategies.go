package handler

import (
	"github.com/agoXQ/QuantLab/pkg/tradingplan"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	commonpb "github.com/agoXQ/QuantLab/api/common/v1"
	"github.com/agoXQ/QuantLab/app/gateway/interfaces/middleware"
	strategypb "github.com/agoXQ/QuantLab/app/strategy/pb"
	userpb "github.com/agoXQ/QuantLab/app/user/pb"
	"github.com/agoXQ/QuantLab/pkg/errors"
	"github.com/agoXQ/QuantLab/pkg/formulaprofile"
	"github.com/agoXQ/QuantLab/pkg/response"
)

// registerStrategies mounts /api/v1/strategies.
func (h *Handler) registerStrategies(rg *gin.RouterGroup) {
	s := rg.Group("/strategies")
	s.POST("", h.strategyCreate)
	s.GET("", h.strategyList)
	s.GET("/plan-support", h.planSupport)
	s.GET("/:id", h.strategyGet)
	s.PUT("/:id", h.strategyUpdate)
	s.DELETE("/:id", h.strategyDelete)

	s.POST("/:id/versions", h.strategyCreateVersion)
	s.GET("/:id/versions", h.strategyListVersions)
	s.GET("/versions/:vid", h.strategyGetVersion)

	s.POST("/:id/publish", h.strategyPublish)
	s.POST("/:id/archive", h.strategyArchive)
	s.POST("/:id/fork", h.strategyFork)
}

func (h *Handler) strategyCreate(c *gin.Context) {
	if _, ok := requireLogin(c); !ok {
		return
	}
	var req struct {
		Title       string   `json:"title" binding:"required"`
		Description string   `json:"description"`
		Category    string   `json:"category"`
		Tags        []string `json:"tags"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, errors.ErrInvalidParam)
		return
	}
	out, err := h.svc.Strategy.CreateStrategy(middleware.Outgoing(c), &strategypb.CreateStrategyRequest{
		Title: req.Title, Description: req.Description, Category: req.Category, Tags: req.Tags,
	})
	if err != nil {
		grpcErr(c, err)
		return
	}
	response.Created(c, gin.H{"strategy_id": out.StrategyId})
}

// strategyList routes to SearchStrategies when keyword/tag/category is
// present, otherwise ListStrategies.
func (h *Handler) strategyList(c *gin.Context) {
	keyword := c.Query("keyword")
	tag := c.Query("tag")
	category := c.Query("category")
	authorID := queryInt64(c, "author_id")
	callerID := middleware.CallerID(c)
	if c.Query("purpose") == "forward" {
		owner, ok := requireLogin(c)
		if !ok {
			return
		}
		if c.Query("author_id") != "" && owner != authorID {
			response.Error(c, 403, errors.ErrForbidden)
			return
		}
		for k := range c.Request.URL.Query() {
			switch k {
			case "purpose", "author_id", "limit", "cursor":
			default:
				response.Error(c, 400, errors.ErrInvalidParam)
				return
			}
		}
		out, err := h.svc.Strategy.ListStrategies(middleware.Outgoing(c), &strategypb.ListStrategiesRequest{ForwardOnly: true, ExcludeArchived: true, AuthorId: owner, Limit: queryLimit(c), Cursor: &commonpb.Cursor{NextCursor: queryCursor(c)}})
		if err != nil || !out.GetForwardFiltered() {
			response.Error(c, 503, errors.New(46008, "策略列表暂不可用，请重试"))
			return
		}
		items := make([]gin.H, 0, len(out.Strategies))
		for _, s := range out.Strategies {
			if s.GetAuthorId() == owner && s.Status != commonpb.Status_ARCHIVED {
				items = append(items, gin.H{"id": s.Id, "author_id": owner, "title": s.Title, "status": s.Status})
			}
		}
		response.OKWithMeta(c, gin.H{"items": items}, gin.H{"forward_filtered": true, "next_cursor": out.Cursor.GetNextCursor(), "has_more": out.Cursor.GetHasMore()})
		return
	}
	if keyword != "" || tag != "" || category != "" || c.Query("sort") != "" {
		tags := []string{}
		if tag != "" {
			tags = append(tags, tag)
		}
		out, err := h.svc.Strategy.SearchStrategies(middleware.Outgoing(c), &strategypb.SearchStrategiesRequest{
			Keyword:  keyword,
			Tags:     tags,
			AuthorId: authorID,
			Category: category,
			Sort:     c.Query("sort"),
			Cursor:   &commonpb.Cursor{NextCursor: queryCursor(c)},
			Limit:    queryLimit(c),
		})
		if err != nil {
			grpcErr(c, err)
			return
		}
		response.OKWithMeta(c, gin.H{"items": h.strategyVisibleListPayload(c, out.Strategies, callerID, authorID)}, out.Cursor)
		return
	}
	out, err := h.svc.Strategy.ListStrategies(middleware.Outgoing(c), &strategypb.ListStrategiesRequest{
		AuthorId: authorID,
		Cursor:   &commonpb.Cursor{NextCursor: queryCursor(c)},
		Limit:    queryLimit(c),
	})
	if err != nil {
		grpcErr(c, err)
		return
	}
	response.OKWithMeta(c, gin.H{"items": h.strategyVisibleListPayload(c, out.Strategies, callerID, authorID)}, out.Cursor)
}

func (h *Handler) strategyVisibleListPayload(c *gin.Context, items []*strategypb.Strategy, callerID, authorID int64) []gin.H {
	visible := make([]*strategypb.Strategy, 0, len(items))
	for _, item := range items {
		if item == nil {
			continue
		}
		if authorID > 0 && callerID == authorID {
			visible = append(visible, item)
			continue
		}
		if isPublicStrategy(item) {
			visible = append(visible, item)
		}
	}
	return h.strategyListPayload(c, visible)
}

func (h *Handler) strategyListPayload(c *gin.Context, items []*strategypb.Strategy) []gin.H {
	out := make([]gin.H, 0, len(items))
	userCache := make(map[int64]*userpb.User)
	for _, item := range items {
		if item == nil {
			continue
		}
		authorName := ""
		if u := h.lookupUser(c, item.GetAuthorId(), userCache); u != nil {
			authorName = u.GetUsername()
		}
		out = append(out, gin.H{
			"id":                 item.GetId(),
			"author_id":          item.GetAuthorId(),
			"author_name":        authorName,
			"title":              item.GetTitle(),
			"description":        item.GetDescription(),
			"status":             item.GetStatus(),
			"visibility":         item.GetVisibility(),
			"category":           item.GetCategory(),
			"tags":               item.GetTags(),
			"current_version_id": item.GetCurrentVersionId(),
			"view_count":         item.GetViewCount(),
			"favorite_count":     item.GetFavoriteCount(),
			"fork_count":         item.GetForkCount(),
			"created_at":         item.GetCreatedAt(),
			"updated_at":         item.GetUpdatedAt(),
		})
	}
	return out
}

func (h *Handler) strategyGet(c *gin.Context) {
	id, ok := parseID(c, "id")
	if !ok {
		return
	}
	out, err := h.svc.Strategy.GetStrategy(middleware.Outgoing(c), &strategypb.GetStrategyRequest{StrategyId: id})
	if err != nil {
		grpcErr(c, err)
		return
	}
	if !canReadStrategy(c, out.GetStrategy()) {
		response.Error(c, http.StatusForbidden, errors.ErrForbidden)
		return
	}
	view, err := h.svc.Strategy.RecordStrategyView(middleware.Outgoing(c), &strategypb.RecordStrategyViewRequest{StrategyId: id})
	if err != nil {
		grpcErr(c, err)
		return
	}
	out.Strategy.ViewCount = view.GetViewCount()
	response.OK(c, gin.H{"strategy": out.Strategy})
}

func canReadStrategy(c *gin.Context, st *strategypb.Strategy) bool {
	if st == nil {
		return false
	}
	if isPublicStrategy(st) || st.GetVisibility() == commonpb.Visibility_UNLISTED {
		return true
	}
	return middleware.CallerID(c) > 0 && middleware.CallerID(c) == st.GetAuthorId()
}

func isPublicStrategy(st *strategypb.Strategy) bool {
	if st == nil {
		return false
	}
	return st.GetVisibility() == commonpb.Visibility_PUBLIC && st.GetStatus() == commonpb.Status_PUBLISHED
}

func canViewStrategyFormula(c *gin.Context, st *strategypb.Strategy) bool {
	if st == nil {
		return false
	}
	if isPublicStrategy(st) || st.GetVisibility() == commonpb.Visibility_UNLISTED {
		return true
	}
	return middleware.CallerID(c) > 0 && middleware.CallerID(c) == st.GetAuthorId()
}

func strategyVersionsPayload(items []*strategypb.StrategyVersion, canViewFormula bool) []gin.H {
	out := make([]gin.H, 0, len(items))
	for _, item := range items {
		out = append(out, strategyVersionPayload(item, canViewFormula))
	}
	return out
}

func strategyVersionPayload(v *strategypb.StrategyVersion, canViewFormula bool) gin.H {
	if v == nil {
		return gin.H{}
	}
	profile := string(formulaprofile.StoredSource(v.GetFormulaProfile()))
	formulaText := v.GetFormulaText()
	buyRule := v.GetBuyRule()
	sellRule := v.GetSellRule()
	riskRule := v.GetRiskRule()
	positionRule := v.GetPositionRule()
	rebalanceRule := v.GetRebalanceRule()
	plan := v.TradingPlan
	rankingRule := v.GetRankingRule()
	if !canViewFormula {
		formulaText = ""
		buyRule = ""
		sellRule = ""
		riskRule = ""
		positionRule = ""
		rebalanceRule = ""
		rankingRule = ""
		plan = nil
	}
	return gin.H{
		"id":                   v.GetId(),
		"strategy_id":          v.GetStrategyId(),
		"version_no":           v.GetVersionNo(),
		"version_ref":          strconv.FormatInt(v.GetId(), 10),
		"strategy_ref":         strconv.FormatInt(v.GetStrategyId(), 10),
		"formula_text":         formulaText,
		"formula_profile":      profile,
		"buy_rule":             buyRule,
		"sell_rule":            sellRule,
		"risk_rule":            riskRule,
		"position_rule":        positionRule,
		"rebalance_rule":       rebalanceRule,
		"trading_plan":         plan,
		"ranking_rule":         rankingRule,
		"change_log":           v.GetChangeLog(),
		"created_by":           v.GetCreatedBy(),
		"created_at":           v.GetCreatedAt(),
		"can_view_formula":     canViewFormula,
		"can_execute_strategy": true,
	}
}

func (h *Handler) strategyUpdate(c *gin.Context) {
	if _, ok := requireLogin(c); !ok {
		return
	}
	id, ok := parseID(c, "id")
	if !ok {
		return
	}
	var req struct {
		Title       *string   `json:"title"`
		Description *string   `json:"description"`
		Category    *string   `json:"category"`
		Tags        *[]string `json:"tags"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, errors.ErrInvalidParam)
		return
	}
	r := &strategypb.UpdateStrategyRequest{StrategyId: id}
	if req.Title != nil {
		r.Title = *req.Title
	}
	if req.Description != nil {
		r.Description = *req.Description
	}
	if req.Category != nil {
		r.Category = *req.Category
	}
	if req.Tags != nil {
		r.Tags = *req.Tags
	}
	_, err := h.svc.Strategy.UpdateStrategy(middleware.Outgoing(c), r)
	if err != nil {
		grpcErr(c, err)
		return
	}
	response.OK(c, gin.H{})
}

func (h *Handler) strategyDelete(c *gin.Context) {
	if _, ok := requireLogin(c); !ok {
		return
	}
	id, ok := parseID(c, "id")
	if !ok {
		return
	}
	if _, err := h.svc.Strategy.DeleteStrategy(middleware.Outgoing(c), &strategypb.DeleteStrategyRequest{StrategyId: id}); err != nil {
		grpcErr(c, err)
		return
	}
	response.NoContent(c)
}

func (h *Handler) strategyCreateVersion(c *gin.Context) {
	if _, ok := requireLogin(c); !ok {
		return
	}
	id, ok := parseID(c, "id")
	if !ok {
		return
	}
	var req struct {
		FormulaText    string            `json:"formula_text" binding:"required"`
		FormulaProfile string            `json:"formula_profile"`
		BuyRule        string            `json:"buy_rule"`
		SellRule       string            `json:"sell_rule"`
		RiskRule       string            `json:"risk_rule"`
		PositionRule   string            `json:"position_rule"`
		RebalanceRule  string            `json:"rebalance_rule"`
		TradingPlan    *tradingplan.Plan `json:"trading_plan,omitempty"`
		RankingRule    string            `json:"ranking_rule"`
		ChangeLog      string            `json:"change_log"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, errors.ErrInvalidParam)
		return
	}
	if req.TradingPlan != nil && !h.requirePlanSupport(c) {
		return
	}
	out, err := h.svc.Strategy.CreateVersion(middleware.Outgoing(c), &strategypb.CreateVersionRequest{
		StrategyId:     id,
		FormulaProfile: req.FormulaProfile,
		FormulaText:    req.FormulaText,
		BuyRule:        req.BuyRule,
		SellRule:       req.SellRule,
		RiskRule:       req.RiskRule,
		PositionRule:   req.PositionRule,
		RebalanceRule:  req.RebalanceRule,
		RankingRule:    req.RankingRule,
		TradingPlan:    req.TradingPlan.Clone(),
		ChangeLog:      req.ChangeLog,
	})
	if err != nil {
		grpcErr(c, err)
		return
	}
	response.Created(c, gin.H{"version_id": out.VersionId})
}

func (h *Handler) strategyListVersions(c *gin.Context) {
	id, ok := parseID(c, "id")
	if !ok {
		return
	}
	picker := c.Query("purpose") == "forward"
	if picker {
		if _, ok := requireLogin(c); !ok {
			return
		}
	}
	strategy, err := h.svc.Strategy.GetStrategy(middleware.Outgoing(c), &strategypb.GetStrategyRequest{StrategyId: id})
	if err != nil {
		grpcErr(c, err)
		return
	}
	if picker && (strategy.GetStrategy().GetAuthorId() != middleware.CallerID(c) || strategy.GetStrategy().GetStatus() == commonpb.Status_ARCHIVED) {
		response.Error(c, 404, errors.New(46011, "策略已删除或不可用，请重新选择"))
		return
	}
	if !canReadStrategy(c, strategy.GetStrategy()) {
		response.Error(c, http.StatusForbidden, errors.ErrForbidden)
		return
	}
	out, err := h.svc.Strategy.ListVersions(middleware.Outgoing(c), &strategypb.ListVersionsRequest{StrategyId: id, ForwardOnly: picker})
	if err != nil {
		grpcErr(c, err)
		return
	}
	if picker {
		if !out.ForwardFiltered {
			response.Error(c, 503, errors.New(46008, "版本服务暂不可用，请重试"))
			return
		}
		response.OKWithMeta(c, gin.H{"items": strategyVersionsPayload(out.Versions, true), "title": strategy.Strategy.Title}, gin.H{"forward_filtered": true})
		return
	}
	response.OK(c, gin.H{"items": strategyVersionsPayload(out.Versions, canViewStrategyFormula(c, strategy.GetStrategy()))})
}

func (h *Handler) strategyGetVersion(c *gin.Context) {
	vid, ok := parseID(c, "vid")
	if !ok {
		return
	}
	out, err := h.svc.Strategy.GetVersion(middleware.Outgoing(c), &strategypb.GetVersionRequest{VersionId: vid})
	if err != nil {
		grpcErr(c, err)
		return
	}
	strategy, err := h.svc.Strategy.GetStrategy(middleware.Outgoing(c), &strategypb.GetStrategyRequest{StrategyId: out.GetVersion().GetStrategyId()})
	if err != nil {
		grpcErr(c, err)
		return
	}
	if !canReadStrategy(c, strategy.GetStrategy()) {
		response.Error(c, http.StatusForbidden, errors.ErrForbidden)
		return
	}
	response.OK(c, gin.H{"version": strategyVersionPayload(out.Version, canViewStrategyFormula(c, strategy.GetStrategy()))})
}

func (h *Handler) strategyPublish(c *gin.Context) {
	if _, ok := requireLogin(c); !ok {
		return
	}
	id, ok := parseID(c, "id")
	if !ok {
		return
	}
	var req struct {
		VersionID int64 `json:"version_id"`
	}
	_ = c.ShouldBindJSON(&req)
	if _, err := h.svc.Strategy.PublishStrategy(middleware.Outgoing(c), &strategypb.PublishStrategyRequest{
		StrategyId: id, VersionId: req.VersionID,
	}); err != nil {
		grpcErr(c, err)
		return
	}
	response.OK(c, gin.H{})
}

func (h *Handler) strategyArchive(c *gin.Context) {
	if _, ok := requireLogin(c); !ok {
		return
	}
	id, ok := parseID(c, "id")
	if !ok {
		return
	}
	if _, err := h.svc.Strategy.ArchiveStrategy(middleware.Outgoing(c), &strategypb.ArchiveStrategyRequest{StrategyId: id}); err != nil {
		grpcErr(c, err)
		return
	}
	response.OK(c, gin.H{})
}

func (h *Handler) strategyFork(c *gin.Context) {
	if _, ok := requireLogin(c); !ok {
		return
	}
	id, ok := parseID(c, "id")
	if !ok {
		return
	}
	out, err := h.svc.Strategy.ForkStrategy(middleware.Outgoing(c), &strategypb.ForkStrategyRequest{SourceStrategyId: id})
	if err != nil {
		grpcErr(c, err)
		return
	}
	response.Created(c, gin.H{"strategy_id": out.NewStrategyId, "new_strategy_id": out.NewStrategyId})
}
