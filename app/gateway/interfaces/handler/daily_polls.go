package handler

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	d "github.com/agoXQ/QuantLab/app/community/domain/content"
	co "github.com/agoXQ/QuantLab/app/community/pb"
	"github.com/agoXQ/QuantLab/app/gateway/interfaces/middleware"
	"github.com/agoXQ/QuantLab/app/market/pb"
	"github.com/agoXQ/QuantLab/pkg/errors"
	"github.com/agoXQ/QuantLab/pkg/response"
	"github.com/gin-gonic/gin"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

var shanghai = time.FixedZone("Asia/Shanghai", 8*3600)

func boardError(c *gin.Context, err error) {
	s := status.Convert(err)
	if s.Code() == codes.FailedPrecondition {
		msgs := map[string]string{"POLL_CLOSED": "投票已结束", "SHARE_REMOVED": "分享已删除", "SOURCE_CHANGED": "公式来源已变更，请重新打开"}
		if msg := msgs[s.Message()]; msg != "" {
			response.ErrorWithReason(c, 409, errors.New(20007, msg), s.Message())
			return
		}
	}
	grpcErr(c, err)
}

func unavailable(c *gin.Context) {
	grpcErr(c, status.Error(codes.Unavailable, "数据暂不可用，请重试"))
}

func stockObject(date, code string) int64 {
	v, _ := strconv.ParseInt(strings.ReplaceAll(date, "-", "")+code, 10, 64)
	return v
}

func prediction(c *co.Content) *d.StockShare {
	if c.GetContentType() != d.StockPredictionType || c.ObjectId <= 0 {
		return nil
	}
	day := time.Unix(c.CreatedAt, 0).In(shanghai).Format(time.DateOnly)
	code := fmt.Sprintf("%06d", c.ObjectId%1000000)
	if code == "000000" || stockObject(day, code) != c.ObjectId || day > time.Now().In(shanghai).Format(time.DateOnly) {
		return nil
	}
	for direction, label := range stockPredictionLabels {
		suffix := "（" + code + "）· 未来 5 个交易日" + label
		prefix := "我在 " + day + " 的走势投票中选择了" + label + "。"
		if !strings.HasSuffix(c.Title, suffix) || c.Summary != prefix && !strings.HasPrefix(c.Summary, prefix+"\n\n") {
			continue
		}
		s := &d.StockShare{Code: code, Date: day, Name: strings.TrimSuffix(c.Title, suffix), Direction: direction, Reason: strings.TrimPrefix(strings.TrimPrefix(c.Summary, prefix), "\n\n")}
		if s.Name == "" {
			return nil
		}
		if x := d.Decode(c.ExtraJson).Stock; x != nil && *x != *s {
			return nil
		}
		return s
	}
	return nil
}

func pollJSON(p *pb.StockPoll) gin.H {
	var up, down, mine any
	if p.UpTenths != nil {
		up, down = *p.UpTenths, 1000-*p.UpTenths
	}
	if p.Mine != "" {
		mine = p.Mine
	}
	state := "open"
	if p.Closed {
		state = "closed"
	}
	return gin.H{"up_tenths": up, "down_tenths": down, "mine": mine, "state": state, "server_time": p.ServerTime, "closes_at": p.ClosesAt}
}

func pollItem(id int64, s *d.StockShare, p *pb.StockPoll) gin.H {
	return gin.H{"available": true, "content_id": id, "code": s.Code, "name": s.Name, "vote_date": s.Date, "author_direction": s.Direction, "reason": s.Reason, "poll": pollJSON(p)}
}

func (h *Handler) predictionPolls(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	ids, ok := parseReactionIDs(c)
	if !ok {
		response.Error(c, 400, errors.ErrInvalidParam)
		return
	}
	ctx := middleware.Outgoing(c)
	posts, err := h.svc.Community.BatchGetVisibleContents(ctx, &co.BatchContentsRequest{Ids: ids})
	if err != nil {
		grpcErr(c, err)
		return
	}
	keys := map[string]*pb.PollKey{}
	rows := map[int64]*co.Content{}
	shares := map[int64]*d.StockShare{}
	for _, row := range posts.Contents {
		s := prediction(row)
		if s == nil {
			continue
		}
		rows[row.Id] = row
		shares[row.Id] = s
		k := s.Code + s.Date
		if keys[k] == nil {
			keys[k] = &pb.PollKey{Code: s.Code, VoteDate: s.Date}
		}
		keys[k].Authors = append(keys[k].Authors, row.AuthorId)
	}
	polls := map[string]*pb.StockPoll{}
	if len(keys) > 0 {
		if h.svc.MarketDashboard == nil {
			unavailable(c)
			return
		}
		batch := &pb.PollBatch{}
		for _, key := range keys {
			batch.Keys = append(batch.Keys, key)
		}
		out, err := h.svc.MarketDashboard.BatchStockPolls(ctx, batch)
		if err != nil {
			grpcErr(c, err)
			return
		}
		for _, p := range out.Items {
			polls[p.Code+p.VoteDate] = p
		}
	}
	items := make([]gin.H, len(ids))
	for i, id := range ids {
		items[i] = gin.H{"content_id": id, "available": false}
		if s := shares[id]; s != nil {
			if p := polls[s.Code+s.Date]; p != nil && p.Authors[rows[id].AuthorId] == s.Direction {
				items[i] = pollItem(id, s, p)
			}
		}
	}
	response.OK(c, gin.H{"items": items})
}

type voteBody struct {
	Direction string `json:"direction" binding:"required,oneof=up down"`
	Date      string `json:"vote_date" binding:"required,datetime=2006-01-02"`
}

func (h *Handler) postVote(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	if _, ok := requireLogin(c); !ok {
		return
	}
	id, ok := parseID(c, "id")
	if !ok {
		return
	}
	var body voteBody
	if c.ShouldBindJSON(&body) != nil {
		response.Error(c, 400, errors.ErrInvalidParam)
		return
	}
	ctx := middleware.Outgoing(c)
	post, err := h.svc.Community.GetContent(ctx, &co.GetContentRequest{ContentId: id})
	if err != nil {
		grpcErr(c, err)
		return
	}
	s := prediction(post.Content)
	if s == nil {
		response.Error(c, 400, errors.ErrInvalidParam)
		return
	}
	if s.Date != body.Date || s.Date != time.Now().In(shanghai).Format(time.DateOnly) {
		boardError(c, status.Error(codes.FailedPrecondition, "POLL_CLOSED"))
		return
	}
	if h.svc.MarketDashboard == nil {
		unavailable(c)
		return
	}
	key := &pb.PollKey{Code: s.Code, VoteDate: s.Date, Authors: []int64{post.Content.AuthorId}}
	out, err := h.svc.MarketDashboard.BatchStockPolls(ctx, &pb.PollBatch{Keys: []*pb.PollKey{key}})
	if err != nil {
		boardError(c, err)
		return
	}
	if len(out.Items) != 1 || out.Items[0].Authors[post.Content.AuthorId] != s.Direction {
		response.Error(c, 400, errors.ErrInvalidParam)
		return
	}
	p, err := h.svc.MarketDashboard.CastDailyVote(ctx, &pb.DailyVote{Key: key, Direction: body.Direction})
	if err != nil {
		boardError(c, err)
		return
	}
	response.OK(c, pollItem(id, s, p))
}

func (h *Handler) dailyPoll(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	if _, ok := requireLogin(c); !ok {
		return
	}
	if h.svc.MarketDashboard == nil {
		unavailable(c)
		return
	}
	ctx := middleware.Outgoing(c)
	key := &pb.PollKey{Code: c.Param("code")}
	var p *pb.StockPoll
	var err error
	if c.Request.Method == "POST" {
		var body voteBody
		if c.ShouldBindJSON(&body) != nil {
			response.Error(c, 400, errors.ErrInvalidParam)
			return
		}
		key.VoteDate = body.Date
		p, err = h.svc.MarketDashboard.CastDailyVote(ctx, &pb.DailyVote{Key: key, Direction: body.Direction})
	} else {
		var out *pb.PollResults
		out, err = h.svc.MarketDashboard.BatchStockPolls(ctx, &pb.PollBatch{Keys: []*pb.PollKey{key}})
		if len(out.GetItems()) > 0 {
			p = out.Items[0]
		}
	}
	if err != nil {
		boardError(c, err)
		return
	}
	if p == nil {
		response.Error(c, 404, errors.ErrNotFound)
		return
	}
	data := gin.H{"code": p.Code, "name": p.Name, "vote_date": p.VoteDate, "poll": pollJSON(p)}
	if h.svc.Community != nil {
		lookup, cancel := context.WithTimeout(ctx, 750*time.Millisecond)
		defer cancel()
		state, e := h.svc.Community.StockShareState(lookup, &co.StockShareRequest{ObjectId: stockObject(p.VoteDate, p.Code)})
		if e == nil {
			switch {
			case state.Deleted:
				data["share_state"] = "removed"
			case state.ContentId > 0:
				data["share_state"] = "published"
				data["content_id"] = state.ContentId
			default:
				data["share_state"] = "none"
			}
		}
	}
	response.OK(c, data)
}
