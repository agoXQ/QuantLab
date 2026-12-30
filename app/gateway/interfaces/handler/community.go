package handler

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	domContent "github.com/agoXQ/QuantLab/app/community/domain/content"
	"github.com/agoXQ/QuantLab/app/community/domain/reaction"

	"github.com/gin-gonic/gin"

	commonpb "github.com/agoXQ/QuantLab/api/common/v1"
	communitypb "github.com/agoXQ/QuantLab/app/community/pb"
	"github.com/agoXQ/QuantLab/app/gateway/interfaces/middleware"
	userpb "github.com/agoXQ/QuantLab/app/user/pb"
	"github.com/agoXQ/QuantLab/pkg/errors"
	"github.com/agoXQ/QuantLab/pkg/response"
)

// registerCommunity mounts /api/v1/community.
func (h *Handler) registerCommunity(rg *gin.RouterGroup) {
	co := rg.Group("/community")
	co.POST("/contents", h.communityCreateContent)
	co.GET("/contents/:id", h.communityGetContent)
	co.GET("/feed", h.communityFeed)
	co.GET("/reactions", h.communityReactions)
	co.POST("/contents/:id/likes", h.communityLike)
	co.DELETE("/contents/:id/likes", h.communityUnlike)
	co.POST("/contents/:id/favorites", h.communityFavorite)
	co.DELETE("/contents/:id/favorites", h.communityUnfavorite)
	co.POST("/contents/:id/comments", h.communityCreateComment)
	co.GET("/contents/:id/comments", h.communityListComments)
	co.DELETE("/comments/:id", h.communityDeleteComment)
	co.GET("/users/:id/profile", h.communityUserProfile)
	co.GET("/users/:id/contents", h.communityUserContents)
}

func (h *Handler) communityCreateContent(c *gin.Context) {
	if _, ok := requireLogin(c); !ok {
		return
	}
	var req struct {
		ContentType string `json:"content_type" binding:"required"`
		ObjectID    int64  `json:"object_id"`
		Title       string `json:"title"`
		Summary     string `json:"summary"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, errors.ErrInvalidParam)
		return
	}
	switch strings.ToLower(strings.TrimSpace(req.ContentType)) {
	case domContent.PredictionType, domContent.StockPredictionType:
		response.Error(c, http.StatusBadRequest, errors.ErrInvalidParam)
		return
	}
	out, err := h.svc.Community.CreateContent(middleware.Outgoing(c), &communitypb.CreateContentRequest{
		ContentType: req.ContentType, ObjectId: req.ObjectID, Title: req.Title, Summary: req.Summary,
	})
	if err != nil {
		grpcErr(c, err)
		return
	}
	response.Created(c, gin.H{"content_id": out.ContentId})
}

func (h *Handler) communityGetContent(c *gin.Context) {
	id, ok := parseID(c, "id")
	if !ok {
		return
	}
	out, err := h.svc.Community.GetContent(c.Request.Context(), &communitypb.GetContentRequest{ContentId: id})
	if err != nil {
		grpcErr(c, err)
		return
	}
	response.OK(c, gin.H{"content": out.Content})
}

func (h *Handler) communityFeed(c *gin.Context) {
	out, err := h.svc.Community.GetFeed(c.Request.Context(), &communitypb.GetFeedRequest{
		Cursor: &commonpb.Cursor{NextCursor: queryCursor(c)}, Limit: queryLimit(c),
	})
	if err != nil {
		grpcErr(c, err)
		return
	}
	response.OKWithMeta(c, gin.H{"items": out.Items}, out.Cursor)
}

func (h *Handler) communityLike(c *gin.Context) {
	if _, ok := requireLogin(c); !ok {
		return
	}
	id, ok := parseID(c, "id")
	if !ok {
		return
	}
	if _, err := h.svc.Community.LikeContent(middleware.Outgoing(c), &communitypb.LikeContentRequest{ContentId: id}); err != nil {
		grpcErr(c, err)
		return
	}
	response.OK(c, gin.H{})
}

func (h *Handler) communityUnlike(c *gin.Context) {
	if _, ok := requireLogin(c); !ok {
		return
	}
	id, ok := parseID(c, "id")
	if !ok {
		return
	}
	if _, err := h.svc.Community.UnlikeContent(middleware.Outgoing(c), &communitypb.UnlikeContentRequest{ContentId: id}); err != nil {
		grpcErr(c, err)
		return
	}
	response.NoContent(c)
}

func (h *Handler) communityFavorite(c *gin.Context) {
	if _, ok := requireLogin(c); !ok {
		return
	}
	id, ok := parseID(c, "id")
	if !ok {
		return
	}
	if _, err := h.svc.Community.FavoriteContent(middleware.Outgoing(c), &communitypb.FavoriteContentRequest{ContentId: id}); err != nil {
		grpcErr(c, err)
		return
	}
	response.OK(c, gin.H{})
}

func (h *Handler) communityUnfavorite(c *gin.Context) {
	if _, ok := requireLogin(c); !ok {
		return
	}
	id, ok := parseID(c, "id")
	if !ok {
		return
	}
	if _, err := h.svc.Community.UnfavoriteContent(middleware.Outgoing(c), &communitypb.UnfavoriteContentRequest{ContentId: id}); err != nil {
		grpcErr(c, err)
		return
	}
	response.NoContent(c)
}

func (h *Handler) communityCreateComment(c *gin.Context) {
	if _, ok := requireLogin(c); !ok {
		return
	}
	id, ok := parseID(c, "id")
	if !ok {
		return
	}
	var req struct {
		ParentID int64  `json:"parent_id"`
		Body     string `json:"body" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, errors.ErrInvalidParam)
		return
	}
	out, err := h.svc.Community.CreateComment(middleware.Outgoing(c), &communitypb.CreateCommentRequest{
		ContentId: id, ParentId: req.ParentID, Body: req.Body,
	})
	if err != nil {
		grpcErr(c, err)
		return
	}
	response.Created(c, gin.H{"comment_id": out.CommentId})
}

func (h *Handler) communityListComments(c *gin.Context) {
	id, ok := parseID(c, "id")
	if !ok {
		return
	}
	out, err := h.svc.Community.ListComments(c.Request.Context(), &communitypb.ListCommentsRequest{
		ContentId: id, Cursor: &commonpb.Cursor{NextCursor: queryCursor(c)}, Limit: queryLimit(c),
	})
	if err != nil {
		grpcErr(c, err)
		return
	}
	response.OKWithMeta(c, gin.H{"items": h.communityCommentItems(c.Request.Context(), out.Comments)}, out.Cursor)
}

type communityAuthor struct {
	Name   string `json:"name"`
	Avatar string `json:"avatar,omitempty"`
}

type communityCommentItem struct {
	*communitypb.Comment
	Author *communityAuthor `json:"author,omitempty"`
}

func (h *Handler) communityCommentItems(ctx context.Context, comments []*communitypb.Comment) []communityCommentItem {
	items := make([]communityCommentItem, len(comments))
	for i, comment := range comments {
		items[i].Comment = comment
	}
	if h.svc.User == nil || len(items) == 0 {
		return items
	}
	ctx, cancel := context.WithTimeout(ctx, 750*time.Millisecond)
	defer cancel()
	var lookups sync.WaitGroup
	slots := make(chan struct{}, 6)
	var mu sync.Mutex
	authors := make(map[int64]*communityAuthor)
	seen := make(map[int64]bool)
	for _, comment := range comments {
		id := comment.GetUserId()
		if id <= 0 || seen[id] {
			continue
		}
		if ctx.Err() != nil {
			break
		}
		seen[id] = true
		slots <- struct{}{}
		lookups.Add(1)
		go func() {
			defer lookups.Done()
			defer func() { <-slots }()
			out, err := h.svc.User.GetUser(ctx, &userpb.GetUserRequest{UserId: id})
			if err != nil || out.GetUser() == nil {
				return
			}
			user := out.GetUser()
			name := strings.TrimSpace(user.GetNickname())
			if name == "" {
				name = strings.TrimSpace(user.GetUsername())
			}
			mu.Lock()
			authors[id] = &communityAuthor{Name: name, Avatar: user.GetAvatar()}
			mu.Unlock()
		}()
	}
	lookups.Wait()
	for i := range items {
		items[i].Author = authors[items[i].GetUserId()]
	}
	return items
}

func (h *Handler) communityDeleteComment(c *gin.Context) {
	if _, ok := requireLogin(c); !ok {
		return
	}
	id, ok := parseID(c, "id")
	if !ok {
		return
	}
	if _, err := h.svc.Community.DeleteComment(middleware.Outgoing(c), &communitypb.DeleteCommentRequest{CommentId: id}); err != nil {
		grpcErr(c, err)
		return
	}
	response.NoContent(c)
}

func (h *Handler) communityUserProfile(c *gin.Context) {
	id, ok := parseID(c, "id")
	if !ok {
		return
	}
	out, err := h.svc.Community.GetProfile(c.Request.Context(), &communitypb.GetProfileRequest{UserId: id})
	if err != nil {
		grpcErr(c, err)
		return
	}
	response.OK(c, gin.H{"profile": out.Profile})
}

func (h *Handler) communityUserContents(c *gin.Context) {
	id, ok := parseID(c, "id")
	if !ok {
		return
	}
	out, err := h.svc.Community.ListUserContents(c.Request.Context(), &communitypb.ListUserContentsRequest{
		UserId: id, Cursor: &commonpb.Cursor{NextCursor: queryCursor(c)}, Limit: queryLimit(c),
	})
	if err != nil {
		grpcErr(c, err)
		return
	}
	response.OKWithMeta(c, gin.H{"items": out.Contents}, out.Cursor)
}

var _ = http.StatusOK

func (h *Handler) communityReactions(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	if _, ok := requireLogin(c); !ok {
		return
	}
	ids, ok := parseReactionIDs(c)
	if !ok {
		response.Error(c, http.StatusBadRequest, errors.New(errors.ErrInvalidParam.Code, "帖子编号无效"))
		return
	}
	out, err := h.svc.Community.BatchGetReactions(middleware.Outgoing(c), &communitypb.BatchGetReactionsRequest{ContentIds: ids})
	if err != nil {
		grpcErr(c, err)
		return
	}
	// Protobuf omits false and zero in JSON. Include them explicitly only for visible posts.
	items := make([]gin.H, 0, len(out.Items))
	for _, s := range out.Items {
		item := gin.H{"content_id": s.ContentId, "available": s.Available}
		if s.Available {
			item["liked"], item["favorited"] = s.Liked, s.Favorited
			item["like_count"], item["favorite_count"] = s.LikeCount, s.FavoriteCount
		}
		items = append(items, item)
	}
	response.OK(c, gin.H{"items": items})
}

func parseReactionIDs(c *gin.Context) ([]int64, bool) {
	q := c.Request.URL.Query()
	if len(q) != 1 || len(q["ids"]) != 1 {
		return nil, false
	}
	parts := strings.Split(q.Get("ids"), ",")
	if len(parts) > reaction.MaxBatchSize {
		return nil, false
	}
	ids := make([]int64, len(parts))
	for i, part := range parts {
		id, err := strconv.ParseUint(part, 10, 53)
		if err != nil {
			return nil, false
		}
		ids[i] = int64(id)
	}
	return ids, reaction.ValidIDs(ids)
}
