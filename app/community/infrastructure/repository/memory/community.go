// Package memory provides in-memory implementations of Community repositories.
package memory

import (
	"context"
	"slices"
	"sort"
	"sync"
	"time"

	commonv1 "github.com/agoXQ/QuantLab/api/common/v1"
	domComment "github.com/agoXQ/QuantLab/app/community/domain/comment"
	domContent "github.com/agoXQ/QuantLab/app/community/domain/content"
	communityErr "github.com/agoXQ/QuantLab/app/community/domain/errors"
	"github.com/agoXQ/QuantLab/app/community/domain/reaction"
)

type Repository struct {
	mu            sync.RWMutex
	contents      map[int64]*domContent.Content
	comments      map[int64]*domComment.Comment
	likes         map[reactionKey]struct{}
	favorites     map[reactionKey]struct{}
	nextContentID int64
	nextCommentID int64
}

type reactionKey struct {
	ContentID int64
	UserID    int64
}

func NewRepository() *Repository {
	return &Repository{
		contents:  map[int64]*domContent.Content{},
		comments:  map[int64]*domComment.Comment{},
		likes:     map[reactionKey]struct{}{},
		favorites: map[reactionKey]struct{}{},
	}
}

func cloneContent(c *domContent.Content) *domContent.Content {
	if c == nil {
		return nil
	}
	cp := *c
	return &cp
}

func cloneComment(c *domComment.Comment) *domComment.Comment {
	if c == nil {
		return nil
	}
	cp := *c
	return &cp
}

func (r *Repository) Create(_ context.Context, c *domContent.Content) error {
	if err := c.Validate(); err != nil {
		return err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if c.ContentType == domContent.PredictionType || c.ContentType == domContent.StockPredictionType {
		for _, row := range r.contents {
			if row.ContentType == c.ContentType && row.AuthorID == c.AuthorID && row.ObjectID == c.ObjectID {
				if row.Status == commonv1.Status_DELETED {
					return communityErr.ErrRemoved
				}
				c.ID = row.ID
				return nil
			}
		}
	}
	r.nextContentID++
	c.ID = r.nextContentID
	r.contents[c.ID] = cloneContent(c)
	return nil
}

func (r *Repository) Get(_ context.Context, id int64) (*domContent.Content, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	row, ok := r.contents[id]
	if !ok || row.Status == commonv1.Status_DELETED {
		return nil, communityErr.ErrContentNotFound
	}
	return cloneContent(row), nil
}

func (r *Repository) ListFeed(_ context.Context, filter domContent.ListFilter) ([]*domContent.Content, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	rows := make([]*domContent.Content, 0, len(r.contents))
	for _, row := range r.contents {
		if row.Status != commonv1.Status_PUBLISHED || row.Visibility != commonv1.Visibility_PUBLIC {
			continue
		}
		rows = append(rows, cloneContent(row))
	}
	sortContents(rows)
	return sliceContents(rows, filter.Offset, filter.Limit), nil
}

func (r *Repository) ListByAuthor(_ context.Context, filter domContent.ListFilter) ([]*domContent.Content, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	rows := make([]*domContent.Content, 0)
	for _, row := range r.contents {
		if row.AuthorID != filter.AuthorID || !row.Visible() {
			continue
		}
		rows = append(rows, cloneContent(row))
	}
	sortContents(rows)
	return sliceContents(rows, filter.Offset, filter.Limit), nil
}

func (r *Repository) CountByAuthor(_ context.Context, authorID int64) (int64, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	var count int64
	for _, row := range r.contents {
		if row.AuthorID == authorID && row.Visible() {
			count++
		}
	}
	return count, nil
}

func (r *Repository) CreateComment(_ context.Context, c *domComment.Comment) error {
	if err := c.Validate(); err != nil {
		return err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	root := r.contents[c.ContentID]
	if !root.Visible() {
		return communityErr.ErrContentNotFound
	}
	if c.ParentID != 0 {
		p := r.comments[c.ParentID]
		if p == nil || p.ContentID != root.ID || p.Status == domComment.StatusDeleted {
			return communityErr.ErrInvalidComment
		}
	}
	root.CommentCount++
	r.nextCommentID++
	c.ID = r.nextCommentID
	r.comments[c.ID] = cloneComment(c)
	return nil
}

func (r *Repository) GetComment(_ context.Context, id int64) (*domComment.Comment, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	row, ok := r.comments[id]
	if !ok || row.Status == domComment.StatusDeleted {
		return nil, communityErr.ErrCommentNotFound
	}
	return cloneComment(row), nil
}

func (r *Repository) ListByContent(_ context.Context, filter domComment.ListFilter) ([]*domComment.Comment, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	if !r.contents[filter.ContentID].Visible() {
		return nil, communityErr.ErrContentNotFound
	}
	rows := make([]*domComment.Comment, 0)
	for _, row := range r.comments {
		if row.ContentID != filter.ContentID || row.Status == domComment.StatusDeleted {
			continue
		}
		rows = append(rows, cloneComment(row))
	}
	sort.Slice(rows, func(i, j int) bool {
		if !rows[i].CreatedAt.Equal(rows[j].CreatedAt) {
			return rows[i].CreatedAt.Before(rows[j].CreatedAt)
		}
		return rows[i].ID < rows[j].ID
	})
	return sliceComments(rows, filter.Offset, filter.Limit), nil
}

func (r *Repository) DeleteComment(_ context.Context, id, user int64) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	row, ok := r.comments[id]
	if !ok || row.Status == domComment.StatusDeleted {
		return communityErr.ErrCommentNotFound
	}
	if row.UserID != user {
		return communityErr.ErrForbidden
	}
	root := r.contents[row.ContentID]
	if !root.Visible() {
		return communityErr.ErrContentNotFound
	}
	root.CommentCount = addNonNegative(root.CommentCount, -1)
	row.Status = domComment.StatusDeleted
	return nil
}

func (r *Repository) SetReaction(_ context.Context, userID, contentID int64, kind reaction.Kind, active bool) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	row := r.contents[contentID]
	if row == nil || row.Visibility != commonv1.Visibility_PUBLIC || row.Status != commonv1.Status_PUBLISHED {
		return communityErr.ErrContentNotFound
	}
	set, count := r.likes, &row.LikeCount
	switch kind {
	case reaction.Like:
	case reaction.Favorite:
		set, count = r.favorites, &row.FavoriteCount
	default:
		return communityErr.ErrInvalidContent
	}
	key := reactionKey{ContentID: contentID, UserID: userID}
	if _, exists := set[key]; exists == active {
		return nil
	}
	if active {
		set[key] = struct{}{}
		*count++
	} else {
		if *count <= 0 {
			return reaction.ErrCounterMismatch
		}
		delete(set, key)
		*count--
	}
	return nil
}

func sortContents(rows []*domContent.Content) {
	sort.Slice(rows, func(i, j int) bool {
		if !rows[i].CreatedAt.Equal(rows[j].CreatedAt) {
			return rows[i].CreatedAt.After(rows[j].CreatedAt)
		}
		return rows[i].ID > rows[j].ID
	})
}

func sliceContents(rows []*domContent.Content, offset, limit int) []*domContent.Content {
	if offset < 0 {
		offset = 0
	}
	if offset >= len(rows) {
		return nil
	}
	if limit <= 0 {
		limit = len(rows) - offset
	}
	end := offset + limit
	if end > len(rows) {
		end = len(rows)
	}
	return rows[offset:end]
}

func sliceComments(rows []*domComment.Comment, offset, limit int) []*domComment.Comment {
	if offset < 0 {
		offset = 0
	}
	if offset >= len(rows) {
		return nil
	}
	if limit <= 0 {
		limit = len(rows) - offset
	}
	end := offset + limit
	if end > len(rows) {
		end = len(rows)
	}
	return rows[offset:end]
}

func addNonNegative(current, delta int64) int64 {
	next := current + delta
	if next < 0 {
		return 0
	}
	return next
}

func (r *Repository) States(_ context.Context, userID int64, ids []int64) (map[int64]reaction.State, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	result := make(map[int64]reaction.State, len(ids))
	for _, id := range ids {
		row := r.contents[id]
		if row == nil || row.Status != commonv1.Status_PUBLISHED || row.Visibility != commonv1.Visibility_PUBLIC {
			continue
		}
		key := reactionKey{ContentID: id, UserID: userID}
		_, liked := r.likes[key]
		_, favorited := r.favorites[key]
		result[id] = reaction.State{Liked: liked, Favorited: favorited, LikeCount: row.LikeCount, FavoriteCount: row.FavoriteCount}
	}
	return result, nil
}

func (r *Repository) ListBoard(_ context.Context, f domContent.BoardFilter) ([]*domContent.Content, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	var out []*domContent.Content
	for _, c := range r.contents {
		if !c.Visible() || f.Author > 0 && f.Author != c.AuthorID || len(f.Types) > 0 && slices.Contains(f.Types, c.ContentType) == f.Exclude || len(f.IDs) > 0 && !slices.Contains(f.IDs, c.ID) {
			continue
		}
		x := cloneContent(c)
		x.CreatedAt = x.CreatedAt.Truncate(time.Microsecond)
		if f.ID > 0 && (x.CreatedAt.After(f.Before) || x.CreatedAt.Equal(f.Before) && x.ID >= f.ID) {
			continue
		}
		out = append(out, x)
	}
	sortContents(out)
	return sliceContents(out, 0, f.Limit), nil
}
func (r *Repository) ContentState(_ context.Context, user, id, object int64, remove bool) (domContent.State, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var state domContent.State
	c := r.contents[id]
	if object > 0 {
		for _, x := range r.contents {
			if x.AuthorID == user && x.ContentType == domContent.StockPredictionType && x.ObjectID == object {
				c = x
				break
			}
		}
		if c == nil {
			return state, nil
		}
	}
	if c != nil && remove && c.AuthorID != user {
		return state, communityErr.ErrForbidden
	}
	if c == nil || c.AuthorID != user || !c.Visible() && c.Status != commonv1.Status_DELETED {
		return state, communityErr.ErrContentNotFound
	}
	if remove {
		c.Status = commonv1.Status_DELETED
	}
	return domContent.State{ID: c.ID, Deleted: c.Status == commonv1.Status_DELETED}, nil
}
