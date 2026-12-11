// Package memory provides in-memory implementations of Community repositories.
package memory

import (
	"context"
	"sort"
	"sync"

	commonv1 "github.com/agoXQ/QuantLab/api/common/v1"
	domComment "github.com/agoXQ/QuantLab/app/community/domain/comment"
	domContent "github.com/agoXQ/QuantLab/app/community/domain/content"
	communityErr "github.com/agoXQ/QuantLab/app/community/domain/errors"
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
		if row.AuthorID != filter.AuthorID || row.Status == commonv1.Status_DELETED {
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
		if row.AuthorID == authorID && row.Status != commonv1.Status_DELETED {
			count++
		}
	}
	return count, nil
}

func (r *Repository) AddLikeCount(_ context.Context, id int64, delta int64) error {
	return r.addContentCount(id, func(row *domContent.Content) {
		row.LikeCount = addNonNegative(row.LikeCount, delta)
	})
}

func (r *Repository) AddFavoriteCount(_ context.Context, id int64, delta int64) error {
	return r.addContentCount(id, func(row *domContent.Content) {
		row.FavoriteCount = addNonNegative(row.FavoriteCount, delta)
	})
}

func (r *Repository) AddCommentCount(_ context.Context, id int64, delta int64) error {
	return r.addContentCount(id, func(row *domContent.Content) {
		row.CommentCount = addNonNegative(row.CommentCount, delta)
	})
}

func (r *Repository) CreateComment(_ context.Context, c *domComment.Comment) error {
	if err := c.Validate(); err != nil {
		return err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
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

func (r *Repository) DeleteComment(_ context.Context, id int64) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	row, ok := r.comments[id]
	if !ok || row.Status == domComment.StatusDeleted {
		return communityErr.ErrCommentNotFound
	}
	row.Status = domComment.StatusDeleted
	return nil
}

func (r *Repository) AddLike(_ context.Context, contentID, userID int64) (bool, error) {
	return r.addReaction(r.likes, reactionKey{ContentID: contentID, UserID: userID})
}

func (r *Repository) RemoveLike(_ context.Context, contentID, userID int64) (bool, error) {
	return r.removeReaction(r.likes, reactionKey{ContentID: contentID, UserID: userID})
}

func (r *Repository) AddFavorite(_ context.Context, contentID, userID int64) (bool, error) {
	return r.addReaction(r.favorites, reactionKey{ContentID: contentID, UserID: userID})
}

func (r *Repository) RemoveFavorite(_ context.Context, contentID, userID int64) (bool, error) {
	return r.removeReaction(r.favorites, reactionKey{ContentID: contentID, UserID: userID})
}

func (r *Repository) addContentCount(id int64, apply func(*domContent.Content)) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	row, ok := r.contents[id]
	if !ok || row.Status == commonv1.Status_DELETED {
		return communityErr.ErrContentNotFound
	}
	apply(row)
	return nil
}

func (r *Repository) addReaction(set map[reactionKey]struct{}, key reactionKey) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := set[key]; ok {
		return false, nil
	}
	set[key] = struct{}{}
	return true, nil
}

func (r *Repository) removeReaction(set map[reactionKey]struct{}, key reactionKey) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := set[key]; !ok {
		return false, nil
	}
	delete(set, key)
	return true, nil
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
