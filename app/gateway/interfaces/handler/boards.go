package handler

import (
	"context"
	"strconv"
	"strings"
	"time"

	d "github.com/agoXQ/QuantLab/app/community/domain/content"
	"github.com/agoXQ/QuantLab/app/community/pb"
	"github.com/agoXQ/QuantLab/app/gateway/interfaces/middleware"
	user "github.com/agoXQ/QuantLab/app/user/pb"
	"github.com/agoXQ/QuantLab/pkg/errors"
	"github.com/agoXQ/QuantLab/pkg/response"
	"github.com/gin-gonic/gin"
)

func (h *Handler) authors(ctx context.Context, ids []int64) map[int64]*communityAuthor {
	out := map[int64]*communityAuthor{}
	req := &user.AuthorIDs{}
	for _, id := range ids {
		if out[id] == nil {
			out[id] = &communityAuthor{Name: "社区用户"}
			if id > 0 {
				req.UserIds = append(req.UserIds, id)
			}
		}
	}
	if h.svc.User == nil || len(req.UserIds) == 0 {
		return out
	}
	ctx, cancel := context.WithTimeout(ctx, 750*time.Millisecond)
	defer cancel()
	res, err := h.svc.User.BatchPublicAuthors(ctx, req)
	if err == nil {
		for _, u := range res.GetItems() {
			if name := strings.TrimSpace(u.Name); name != "" {
				out[u.UserId] = &communityAuthor{Name: name, Avatar: u.Avatar}
			}
		}
	}
	return out
}

type publicContent struct {
	*pb.Content
	ExtraJSON string           `json:"extra_json,omitempty"`
	Author    *communityAuthor `json:"author"`
	Tags      []string         `json:"tags"`
	Formula   *formulaTools    `json:"formula,omitempty"`
}

func (h *Handler) decorate(ctx context.Context, rows []*pb.Content) []publicContent {
	ids := make([]int64, len(rows))
	for i, row := range rows {
		ids[i] = row.GetAuthorId()
	}
	authors := h.authors(ctx, ids)
	refs, err := h.formulaBatch(ctx, rows)
	out := make([]publicContent, len(rows))
	for i, row := range rows {
		extra := d.Decode(row.GetExtraJson())
		out[i] = publicContent{Content: row, Author: authors[ids[i]], Tags: append([]string{}, extra.Tags...)}
		if row.GetContentType() == "formula" {
			_, out[i].Formula = resolveFormula(row, refs[row.ObjectId], err)
		}
	}
	return out
}

func (h *Handler) feedItems(ctx context.Context, rows []*pb.FeedItem) []gin.H {
	posts := make([]*pb.Content, len(rows))
	for i, row := range rows {
		posts[i] = row.Content
	}
	items := make([]gin.H, len(rows))
	for i, c := range h.decorate(ctx, posts) {
		items[i] = gin.H{"content": c, "score": rows[i].Score, "created_at": rows[i].CreatedAt}
	}
	return items
}

func (h *Handler) boardFeed(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	for k, v := range c.Request.URL.Query() {
		if len(v) != 1 || v[0] == "" || k != "board" && k != "scope" && k != "limit" && k != "cursor" {
			response.Error(c, 400, errors.ErrInvalidParam)
			return
		}
	}
	scope := c.DefaultQuery("scope", "public")
	if scope == "mine" {
		if _, ok := requireLogin(c); !ok {
			return
		}
	}
	limit, err := strconv.ParseUint(c.DefaultQuery("limit", "20"), 10, 8)
	if err != nil || limit == 0 || limit > 100 {
		response.Error(c, 400, errors.ErrInvalidParam)
		return
	}
	ctx := middleware.Outgoing(c)
	out, err := h.svc.Community.ListBoardFeed(ctx, &pb.BoardRequest{Board: c.DefaultQuery("board", "all"), Scope: scope, Cursor: c.Query("cursor"), Limit: int32(limit)})
	if err != nil {
		grpcErr(c, err)
		return
	}
	meta := gin.H{"has_more": out.GetCursor().GetHasMore()}
	if out.GetCursor().GetHasMore() {
		meta["next_cursor"] = out.Cursor.NextCursor
	}
	response.OKWithMeta(c, gin.H{"items": h.feedItems(ctx, out.Items)}, meta)
}

func (h *Handler) managePost(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	if _, ok := requireLogin(c); !ok {
		return
	}
	id, ok := parseID(c, "id")
	if !ok {
		return
	}
	req := &pb.GetContentRequest{ContentId: id}
	ctx := middleware.Outgoing(c)
	if c.Request.Method == "DELETE" {
		if _, err := h.svc.Community.DeleteContent(ctx, req); err != nil {
			grpcErr(c, err)
			return
		}
		response.NoContent(c)
		return
	}
	out, err := h.svc.Community.DeletionState(ctx, req)
	if err != nil {
		grpcErr(c, err)
		return
	}
	response.OK(c, gin.H{"content_id": id, "deleted": out.Deleted})
}
