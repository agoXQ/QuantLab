package handler

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	commonpb "github.com/agoXQ/QuantLab/api/common/v1"
	rankingpb "github.com/agoXQ/QuantLab/app/ranking/pb"
	strategypb "github.com/agoXQ/QuantLab/app/strategy/pb"
	userpb "github.com/agoXQ/QuantLab/app/user/pb"
	"github.com/agoXQ/QuantLab/pkg/errors"
	"github.com/agoXQ/QuantLab/pkg/response"
)

// registerRankings mounts /api/v1/rankings. Ranking data is public.
func (h *Handler) registerRankings(rg *gin.RouterGroup) {
	r := rg.Group("/rankings")
	r.GET("", h.rankingList)
	r.GET("/trainings", h.rankingTrainingList)
	r.GET("/trainings/snapshots", h.rankingTrainingSnapshots)
	r.GET("/strategies/:id", h.rankingStrategyRank)
	r.GET("/strategies/:id/history", h.rankingHistory)
	r.GET("/authors/:id", h.rankingAuthorRank)
	r.GET("/snapshots", h.rankingSnapshots)
}

func (h *Handler) rankingTrainingList(c *gin.Context) {
	out, err := h.svc.Ranking.GetTrainingRanking(c.Request.Context(), &rankingpb.GetTrainingRankingRequest{
		Type:   parseTrainingRankingType(c.Query("type")),
		Period: parseRankingPeriod(c.Query("period")),
		Cursor: &commonpb.Cursor{NextCursor: queryCursor(c)},
		Limit:  queryLimit(c),
	})
	if err != nil {
		grpcErr(c, err)
		return
	}
	h.enrichTrainingRankingItems(c, out.Items)
	response.OKWithMeta(c, gin.H{"items": out.Items}, out.Cursor)
}

func (h *Handler) rankingTrainingSnapshots(c *gin.Context) {
	out, err := h.svc.Ranking.ListTrainingSnapshots(c.Request.Context(), &rankingpb.ListTrainingSnapshotsRequest{
		Type:   parseTrainingRankingType(c.Query("type")),
		Period: parseRankingPeriod(c.Query("period")),
		Cursor: &commonpb.Cursor{NextCursor: queryCursor(c)},
		Limit:  queryLimit(c),
	})
	if err != nil {
		grpcErr(c, err)
		return
	}
	response.OKWithMeta(c, gin.H{"items": out.Snapshots}, out.Cursor)
}

func (h *Handler) rankingList(c *gin.Context) {
	if h.svc == nil || h.svc.Ranking == nil {
		response.Error(c, http.StatusServiceUnavailable, errors.New(50006, "排行榜服务暂不可用"))
		return
	}
	out, err := h.svc.Ranking.GetRanking(c.Request.Context(), &rankingpb.GetRankingRequest{
		Type:   parseRankingType(c.Query("type")),
		Period: parseRankingPeriod(c.Query("period")),
		Cursor: &commonpb.Cursor{NextCursor: queryCursor(c)},
		Limit:  queryLimit(c),
	})
	if err != nil {
		grpcErr(c, err)
		return
	}
	items := h.enrichRankingItems(c, out.Items)
	response.OKWithMeta(c, gin.H{"items": items}, out.Cursor)
}

func (h *Handler) rankingStrategyRank(c *gin.Context) {
	id, ok := parseID(c, "id")
	if !ok {
		return
	}
	out, err := h.svc.Ranking.GetStrategyRank(c.Request.Context(), &rankingpb.GetStrategyRankRequest{
		StrategyId: id, Type: parseRankingType(c.Query("type")),
	})
	if err != nil {
		grpcErr(c, err)
		return
	}
	response.OK(c, out)
}

func (h *Handler) rankingHistory(c *gin.Context) {
	id, ok := parseID(c, "id")
	if !ok {
		return
	}
	out, err := h.svc.Ranking.GetHistoryRanking(c.Request.Context(), &rankingpb.GetHistoryRankingRequest{
		StrategyId: id,
		Type:       parseRankingType(c.Query("type")),
		StartTime:  queryInt64(c, "start_time"),
		EndTime:    queryInt64(c, "end_time"),
	})
	if err != nil {
		grpcErr(c, err)
		return
	}
	response.OK(c, gin.H{"items": out.History})
}

func (h *Handler) rankingAuthorRank(c *gin.Context) {
	id, ok := parseID(c, "id")
	if !ok {
		return
	}
	out, err := h.svc.Ranking.GetAuthorRank(c.Request.Context(), &rankingpb.GetAuthorRankRequest{AuthorId: id})
	if err != nil {
		grpcErr(c, err)
		return
	}
	response.OK(c, out)
}

func (h *Handler) rankingSnapshots(c *gin.Context) {
	out, err := h.svc.Ranking.ListSnapshots(c.Request.Context(), &rankingpb.ListSnapshotsRequest{
		Type:   parseRankingType(c.Query("type")),
		Period: parseRankingPeriod(c.Query("period")),
		Cursor: &commonpb.Cursor{NextCursor: queryCursor(c)},
		Limit:  queryLimit(c),
	})
	if err != nil {
		grpcErr(c, err)
		return
	}
	response.OKWithMeta(c, gin.H{"items": out.Snapshots}, out.Cursor)
}

func parseRankingType(s string) rankingpb.RankingType {
	n, _ := strconv.Atoi(s)
	if n <= 0 {
		return rankingpb.RankingType_RETURN
	}
	return rankingpb.RankingType(n)
}

func parseRankingPeriod(s string) rankingpb.RankingPeriod {
	n, _ := strconv.Atoi(s)
	if n <= 0 {
		return rankingpb.RankingPeriod_ALL_TIME
	}
	return rankingpb.RankingPeriod(n)
}

func parseTrainingRankingType(s string) rankingpb.TrainingRankingType {
	n, _ := strconv.Atoi(s)
	if n <= 0 {
		return rankingpb.TrainingRankingType_TRAINING_TOTAL_PROFIT
	}
	return rankingpb.TrainingRankingType(n)
}

func (h *Handler) enrichTrainingRankingItems(c *gin.Context, items []*rankingpb.TrainingRankingItem) {
	if len(items) == 0 {
		return
	}
	userCache := make(map[int64]*userpb.User)
	for _, item := range items {
		if item == nil {
			continue
		}
		if u := h.lookupUser(c, item.GetUserId(), userCache); u != nil {
			item.Username = u.GetUsername()
		}
	}
}

func (h *Handler) enrichRankingItems(c *gin.Context, items []*rankingpb.RankingItem) []*rankingpb.RankingItem {
	if len(items) == 0 {
		return []*rankingpb.RankingItem{}
	}
	strategyCache := make(map[int64]*strategypb.Strategy)
	userCache := make(map[int64]*userpb.User)
	out := make([]*rankingpb.RankingItem, 0, len(items))
	for _, item := range items {
		if item == nil {
			continue
		}
		st := h.lookupRankingStrategy(c, item.GetStrategyId(), strategyCache)
		if st != nil {
			if !isPublicRankingStrategy(st) {
				continue
			}
			item.StrategyName = st.GetTitle()
			if st.GetAuthorId() > 0 {
				item.AuthorId = st.GetAuthorId()
			}
		}
		if u := h.lookupUser(c, item.GetAuthorId(), userCache); u != nil {
			item.AuthorName = u.GetUsername()
		}
		item.Rank = int32(len(out) + 1)
		out = append(out, item)
	}
	return out
}

func isPublicRankingStrategy(st *strategypb.Strategy) bool {
	if st == nil {
		return false
	}
	return st.GetVisibility() == commonpb.Visibility_PUBLIC && st.GetStatus() == commonpb.Status_PUBLISHED
}

func (h *Handler) lookupRankingStrategy(c *gin.Context, strategyID int64, cache map[int64]*strategypb.Strategy) *strategypb.Strategy {
	if h.svc.Strategy == nil || strategyID <= 0 {
		return nil
	}
	if st, ok := cache[strategyID]; ok {
		return st
	}
	out, err := h.svc.Strategy.GetStrategy(c.Request.Context(), &strategypb.GetStrategyRequest{StrategyId: strategyID})
	if err != nil || out.GetStrategy() == nil {
		cache[strategyID] = nil
		return nil
	}
	cache[strategyID] = out.GetStrategy()
	return out.GetStrategy()
}

func (h *Handler) lookupUser(c *gin.Context, userID int64, cache map[int64]*userpb.User) *userpb.User {
	if h.svc.User == nil || userID <= 0 {
		return nil
	}
	if u, ok := cache[userID]; ok {
		return u
	}
	out, err := h.svc.User.GetUser(c.Request.Context(), &userpb.GetUserRequest{UserId: userID})
	if err != nil || out.GetUser() == nil {
		cache[userID] = nil
		return nil
	}
	cache[userID] = out.GetUser()
	return out.GetUser()
}

var _ = http.StatusOK
