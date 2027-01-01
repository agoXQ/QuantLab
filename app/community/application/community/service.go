package community

import (
	"context"
	"strconv"
	"time"

	commonv1 "github.com/agoXQ/QuantLab/api/common/v1"
	domComment "github.com/agoXQ/QuantLab/app/community/domain/comment"
	domContent "github.com/agoXQ/QuantLab/app/community/domain/content"
	communityErr "github.com/agoXQ/QuantLab/app/community/domain/errors"
	domReaction "github.com/agoXQ/QuantLab/app/community/domain/reaction"
)

type Service interface {
	ListBoardFeed(context.Context, BoardRequest) (*FeedResult, error)
	Visible(context.Context, []int64) ([]*domContent.Content, error)
	ContentState(context.Context, int64, int64, int64, bool) (domContent.State, error)
	BatchGetReactions(ctx context.Context, userID int64, ids []int64) ([]domReaction.State, error)
	CreateContent(ctx context.Context, req CreateContentRequest) (*domContent.Content, error)
	GetContent(ctx context.Context, contentID int64) (*domContent.Content, error)
	GetFeed(ctx context.Context, req PageRequest) (*FeedResult, error)
	LikeContent(ctx context.Context, userID, contentID int64) error
	UnlikeContent(ctx context.Context, userID, contentID int64) error
	FavoriteContent(ctx context.Context, userID, contentID int64) error
	UnfavoriteContent(ctx context.Context, userID, contentID int64) error
	CreateComment(ctx context.Context, req CreateCommentRequest) (*domComment.Comment, error)
	ListComments(ctx context.Context, contentID int64, req PageRequest) (*CommentList, error)
	DeleteComment(ctx context.Context, userID, commentID int64) error
	GetProfile(ctx context.Context, userID int64) (*UserProfile, error)
	ListUserContents(ctx context.Context, userID int64, req PageRequest) (*ContentList, error)
}

type Dependencies struct {
	Contents  domContent.Repository
	Comments  domComment.Repository
	Reactions domReaction.Repository
	Clock     func() time.Time
}

type service struct {
	deps Dependencies
}

func NewService(deps Dependencies) Service {
	if deps.Clock == nil {
		deps.Clock = time.Now
	}
	return &service{deps: deps}
}

func (s *service) CreateContent(ctx context.Context, req CreateContentRequest) (*domContent.Content, error) {
	c := &domContent.Content{
		AuthorID:    req.AuthorID,
		ContentType: req.ContentType,
		ObjectID:    req.ObjectID,
		Title:       req.Title,
		Summary:     req.Summary,
		CreatedAt:   s.deps.Clock(),
	}
	if err := c.Validate(); err != nil {
		return nil, err
	}
	c.CreatedAt = c.CreatedAt.Truncate(time.Microsecond)
	if req.ExtraJSON != "" {
		extra := domContent.Decode(req.ExtraJSON)
		if extra.V != 1 {
			return nil, communityErr.ErrInvalidContent
		}
		if err := extra.Validate(c.ContentType, c.CreatedAt); err != nil {
			return nil, err
		}
		c.ExtraJSON = extra.Encode()
	}
	if err := s.deps.Contents.Create(ctx, c); err != nil {
		return nil, err
	}
	return c, nil
}

func (s *service) GetContent(ctx context.Context, contentID int64) (*domContent.Content, error) {
	if contentID <= 0 {
		return nil, communityErr.ErrInvalidContentID
	}
	content, err := s.deps.Contents.Get(ctx, contentID)
	if err != nil {
		return nil, err
	}
	if content.Status != commonv1.Status_PUBLISHED || content.Visibility != commonv1.Visibility_PUBLIC {
		return nil, communityErr.ErrContentNotFound
	}
	return content, nil
}

func (s *service) GetFeed(ctx context.Context, req PageRequest) (*FeedResult, error) {
	limit, offset := limitOffset(req)
	rows, err := s.deps.Contents.ListFeed(ctx, domContent.ListFilter{Limit: limit + 1, Offset: offset})
	if err != nil {
		return nil, err
	}
	rows, cursor := trimPage(rows, limit, offset)
	items := make([]*FeedItem, 0, len(rows))
	for _, row := range rows {
		items = append(items, &FeedItem{Content: row, Score: feedScore(row), CreatedAt: row.CreatedAt.Unix()})
	}
	return &FeedResult{Items: items, Cursor: cursor}, nil
}

func (s *service) LikeContent(ctx context.Context, userID, contentID int64) error {
	return s.setReaction(ctx, userID, contentID, domReaction.Like, true)
}

func (s *service) UnlikeContent(ctx context.Context, userID, contentID int64) error {
	return s.setReaction(ctx, userID, contentID, domReaction.Like, false)
}

func (s *service) FavoriteContent(ctx context.Context, userID, contentID int64) error {
	return s.setReaction(ctx, userID, contentID, domReaction.Favorite, true)
}

func (s *service) UnfavoriteContent(ctx context.Context, userID, contentID int64) error {
	return s.setReaction(ctx, userID, contentID, domReaction.Favorite, false)
}

func (s *service) setReaction(ctx context.Context, userID, contentID int64, kind domReaction.Kind, active bool) error {
	if err := validateActorContent(userID, contentID); err != nil {
		return err
	}
	return s.deps.Reactions.SetReaction(ctx, userID, contentID, kind, active)
}

func (s *service) CreateComment(ctx context.Context, req CreateCommentRequest) (*domComment.Comment, error) {
	if _, err := s.GetContent(ctx, req.ContentID); err != nil {
		return nil, err
	}
	if req.ParentID > 0 {
		parent, err := s.deps.Comments.GetComment(ctx, req.ParentID)
		if err != nil {
			return nil, err
		}
		if parent.ContentID != req.ContentID {
			return nil, communityErr.ErrInvalidComment
		}
	}
	c := &domComment.Comment{
		ContentID: req.ContentID,
		UserID:    req.UserID,
		ParentID:  req.ParentID,
		Body:      req.Body,
		CreatedAt: s.deps.Clock(),
	}
	if err := c.Validate(); err != nil {
		return nil, err
	}
	if err := s.deps.Comments.CreateComment(ctx, c); err != nil {
		return nil, err
	}

	return c, nil
}

func (s *service) ListComments(ctx context.Context, contentID int64, req PageRequest) (*CommentList, error) {
	if _, err := s.GetContent(ctx, contentID); err != nil {
		return nil, err
	}
	limit, offset := limitOffset(req)
	rows, err := s.deps.Comments.ListByContent(ctx, domComment.ListFilter{ContentID: contentID, Limit: limit + 1, Offset: offset})
	if err != nil {
		return nil, err
	}
	rows, cursor := trimPage(rows, limit, offset)
	return &CommentList{Comments: rows, Cursor: cursor}, nil
}

func (s *service) DeleteComment(ctx context.Context, userID, commentID int64) error {
	if userID <= 0 {
		return communityErr.ErrInvalidUserID
	}
	if commentID <= 0 {
		return communityErr.ErrInvalidCommentID
	}
	c, err := s.deps.Comments.GetComment(ctx, commentID)
	if err != nil {
		return err
	}
	if c.UserID != userID {
		return communityErr.ErrForbidden
	}
	if err := s.deps.Comments.DeleteComment(ctx, commentID, userID); err != nil {
		return err
	}
	return nil
}

func (s *service) GetProfile(ctx context.Context, userID int64) (*UserProfile, error) {
	if userID <= 0 {
		return nil, communityErr.ErrInvalidUserID
	}
	count, err := s.deps.Contents.CountByAuthor(ctx, userID)
	if err != nil {
		return nil, err
	}
	return &UserProfile{
		UserID:       userID,
		Nickname:     "User " + strconv.FormatInt(userID, 10),
		ContentCount: count,
	}, nil
}

func (s *service) ListUserContents(ctx context.Context, userID int64, req PageRequest) (*ContentList, error) {
	if userID <= 0 {
		return nil, communityErr.ErrInvalidUserID
	}
	limit, offset := limitOffset(req)
	rows, err := s.deps.Contents.ListByAuthor(ctx, domContent.ListFilter{AuthorID: userID, Limit: limit + 1, Offset: offset})
	if err != nil {
		return nil, err
	}
	rows, cursor := trimPage(rows, limit, offset)
	return &ContentList{Contents: rows, Cursor: cursor}, nil
}

func validateActorContent(userID, contentID int64) error {
	if userID <= 0 {
		return communityErr.ErrInvalidUserID
	}
	if contentID <= 0 {
		return communityErr.ErrInvalidContentID
	}
	return nil
}

func feedScore(c *domContent.Content) float64 {
	if c == nil {
		return 0
	}
	return float64(c.LikeCount)*3 + float64(c.FavoriteCount)*5 + float64(c.CommentCount)*2 + float64(c.ViewCount)
}

func limitOffset(req PageRequest) (int, int) {
	limit := req.Limit
	if limit <= 0 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}
	offset := 0
	if req.Cursor != "" {
		if n, err := strconv.Atoi(req.Cursor); err == nil && n > 0 {
			offset = n
		}
	}
	return limit, offset
}

func trimPage[T any](rows []T, limit, offset int) ([]T, PageCursor) {
	hasMore := len(rows) > limit
	if hasMore {
		rows = rows[:limit]
	}
	cursor := PageCursor{HasMore: hasMore}
	if hasMore {
		cursor.NextCursor = strconv.Itoa(offset + len(rows))
	}
	return rows, cursor
}

func (s *service) BatchGetReactions(ctx context.Context, userID int64, ids []int64) ([]domReaction.State, error) {
	if userID <= 0 {
		return nil, communityErr.ErrInvalidUserID
	}
	if !domReaction.ValidIDs(ids) {
		return nil, communityErr.ErrInvalidContentID
	}
	states, err := s.deps.Reactions.States(ctx, userID, ids)
	if err != nil {
		return nil, err
	}
	out := make([]domReaction.State, len(ids))
	for i, id := range ids {
		state, visible := states[id]
		state.ContentID, state.Available = id, visible
		if state.LikeCount < 0 || state.FavoriteCount < 0 || state.LikeCount > domReaction.MaxSafeInteger || state.FavoriteCount > domReaction.MaxSafeInteger {
			return nil, domReaction.ErrCounterMismatch
		}
		out[i] = state
	}
	return out, nil
}
