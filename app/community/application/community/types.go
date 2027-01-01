// Package community contains the Community Service application use cases.
package community

import (
	domComment "github.com/agoXQ/QuantLab/app/community/domain/comment"
	domContent "github.com/agoXQ/QuantLab/app/community/domain/content"
)

type CreateContentRequest struct {
	ExtraJSON   string
	AuthorID    int64
	ContentType string
	ObjectID    int64
	Title       string
	Summary     string
}

type CreateCommentRequest struct {
	UserID    int64
	ContentID int64
	ParentID  int64
	Body      string
}

type PageRequest struct {
	Cursor string
	Limit  int
}

type PageCursor struct {
	NextCursor string
	HasMore    bool
}

type FeedItem struct {
	Content   *domContent.Content
	Score     float64
	CreatedAt int64
}

type FeedResult struct {
	Items  []*FeedItem
	Cursor PageCursor
}

type CommentList struct {
	Comments []*domComment.Comment
	Cursor   PageCursor
}

type ContentList struct {
	Contents []*domContent.Content
	Cursor   PageCursor
}

type UserProfile struct {
	UserID         int64
	Nickname       string
	AvatarURL      string
	Bio            string
	FollowerCount  int64
	FollowingCount int64
	ContentCount   int64
}
