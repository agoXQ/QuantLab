// Package errors defines domain-level errors for the Community Service.
package errors

import "errors"

var (
	ErrInvalidUserID    = errors.New("user id is required")
	ErrInvalidContentID = errors.New("content id is required")
	ErrInvalidCommentID = errors.New("comment id is required")
	ErrInvalidContent   = errors.New("invalid content")
	ErrInvalidComment   = errors.New("invalid comment")
	ErrContentNotFound  = errors.New("content not found")
	ErrCommentNotFound  = errors.New("comment not found")
	ErrForbidden        = errors.New("forbidden")
)

var ErrRemoved = errors.New("SHARE_REMOVED")
var ErrClosed = errors.New("POLL_CLOSED")
