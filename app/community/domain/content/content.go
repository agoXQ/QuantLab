// Package content defines the social content aggregate.
package content

import (
	"context"
	"strings"
	"time"

	commonv1 "github.com/agoXQ/QuantLab/api/common/v1"
	communityErr "github.com/agoXQ/QuantLab/app/community/domain/errors"
)

const (
	PredictionType      = "prediction"
	StockPredictionType = "stock_prediction"
	MaxTitleLength      = 256
	MaxSummaryLength    = 2048
)

type Content struct {
	ID            int64
	ContentType   string
	ObjectID      int64
	AuthorID      int64
	Title         string
	Summary       string
	Visibility    commonv1.Visibility
	Status        commonv1.Status
	LikeCount     int64
	FavoriteCount int64
	CommentCount  int64
	ViewCount     int64
	CreatedAt     time.Time
}

func (c *Content) Validate() error {
	if c == nil {
		return communityErr.ErrInvalidContent
	}
	if c.AuthorID <= 0 {
		return communityErr.ErrInvalidUserID
	}
	c.ContentType = strings.TrimSpace(c.ContentType)
	c.Title = strings.TrimSpace(c.Title)
	c.Summary = strings.TrimSpace(c.Summary)
	if c.ContentType == "" || c.Title == "" {
		return communityErr.ErrInvalidContent
	}
	if (c.ContentType == PredictionType && c.ObjectID <= 0) ||
		(c.ContentType == StockPredictionType && (c.ObjectID < 20000101000001 || c.ObjectID%1000000 == 0 || c.Summary == "")) {
		return communityErr.ErrInvalidContent
	}
	if len(c.Title) > MaxTitleLength || len(c.Summary) > MaxSummaryLength {
		return communityErr.ErrInvalidContent
	}
	if c.Visibility == commonv1.Visibility_VISIBILITY_UNSPECIFIED {
		c.Visibility = commonv1.Visibility_PUBLIC
	}
	if c.Status == commonv1.Status_STATUS_UNSPECIFIED {
		c.Status = commonv1.Status_PUBLISHED
	}
	return nil
}

type ListFilter struct {
	AuthorID int64
	Limit    int
	Offset   int
}

type Repository interface {
	Create(ctx context.Context, c *Content) error
	Get(ctx context.Context, id int64) (*Content, error)
	ListFeed(ctx context.Context, filter ListFilter) ([]*Content, error)
	ListByAuthor(ctx context.Context, filter ListFilter) ([]*Content, error)
	CountByAuthor(ctx context.Context, authorID int64) (int64, error)
	AddLikeCount(ctx context.Context, id int64, delta int64) error
	AddFavoriteCount(ctx context.Context, id int64, delta int64) error
	AddCommentCount(ctx context.Context, id int64, delta int64) error
}
