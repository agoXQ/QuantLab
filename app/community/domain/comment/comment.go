// Package comment defines comment rows attached to community content.
package comment

import (
	"context"
	"strings"
	"time"

	communityErr "github.com/agoXQ/QuantLab/app/community/domain/errors"
)

const (
	StatusActive  = "active"
	StatusDeleted = "deleted"

	MaxBodyLength = 4096
)

type Comment struct {
	ID        int64
	ContentID int64
	UserID    int64
	ParentID  int64
	Body      string
	Status    string
	CreatedAt time.Time
}

func (c *Comment) Validate() error {
	if c == nil {
		return communityErr.ErrInvalidComment
	}
	if c.ContentID <= 0 {
		return communityErr.ErrInvalidContentID
	}
	if c.UserID <= 0 {
		return communityErr.ErrInvalidUserID
	}
	c.Body = strings.TrimSpace(c.Body)
	if c.Body == "" || len(c.Body) > MaxBodyLength {
		return communityErr.ErrInvalidComment
	}
	if c.Status == "" {
		c.Status = StatusActive
	}
	return nil
}

type ListFilter struct {
	ContentID int64
	Limit     int
	Offset    int
}

type Repository interface {
	CreateComment(ctx context.Context, c *Comment) error
	GetComment(ctx context.Context, id int64) (*Comment, error)
	ListByContent(ctx context.Context, filter ListFilter) ([]*Comment, error)
	DeleteComment(ctx context.Context, id, user int64) error
}
