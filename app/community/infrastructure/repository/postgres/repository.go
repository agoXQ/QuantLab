package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	commonv1 "github.com/agoXQ/QuantLab/api/common/v1"
	domComment "github.com/agoXQ/QuantLab/app/community/domain/comment"
	domContent "github.com/agoXQ/QuantLab/app/community/domain/content"
	communityErr "github.com/agoXQ/QuantLab/app/community/domain/errors"
)

type Repository struct {
	db *sql.DB
}

func NewRepository(db *sql.DB) *Repository {
	return &Repository{db: db}
}

func (r *Repository) Create(ctx context.Context, c *domContent.Content) error {
	if err := c.Validate(); err != nil {
		return err
	}
	stmt := `
		INSERT INTO community_content (
			content_type, object_id, author_id, title, summary, visibility, status,
			like_count, favorite_count, comment_count, view_count, created_at
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)`
	switch c.ContentType {
	case domContent.StockPredictionType:
		stmt += ` ON CONFLICT (author_id, object_id) WHERE content_type = 'stock_prediction'
            DO UPDATE SET object_id = EXCLUDED.object_id`
	case domContent.PredictionType:
		stmt += ` ON CONFLICT (author_id, object_id) WHERE content_type = 'prediction' AND object_id > 0
            DO UPDATE SET object_id = EXCLUDED.object_id`
	}
	stmt += " RETURNING id"
	if err := r.db.QueryRowContext(ctx, stmt,
		c.ContentType, c.ObjectID, c.AuthorID, c.Title, c.Summary,
		int32(c.Visibility), int32(c.Status),
		c.LikeCount, c.FavoriteCount, c.CommentCount, c.ViewCount, c.CreatedAt,
	).Scan(&c.ID); err != nil {
		return fmt.Errorf("community content repository: create: %w", err)
	}
	return nil
}

func (r *Repository) Get(ctx context.Context, id int64) (*domContent.Content, error) {
	const stmt = `
		SELECT id, content_type, object_id, author_id, title, summary, visibility, status,
		       like_count, favorite_count, comment_count, view_count, created_at
		FROM community_content
		WHERE id = $1 AND status <> $2`
	return scanContent(r.db.QueryRowContext(ctx, stmt, id, int32(commonv1.Status_DELETED)))
}

func (r *Repository) ListFeed(ctx context.Context, filter domContent.ListFilter) ([]*domContent.Content, error) {
	limit, offset := normaliseLimitOffset(filter.Limit, filter.Offset)
	const stmt = `
		SELECT id, content_type, object_id, author_id, title, summary, visibility, status,
		       like_count, favorite_count, comment_count, view_count, created_at
		FROM community_content
		WHERE status = $1 AND visibility = $2
		ORDER BY created_at DESC, id DESC
		LIMIT $3 OFFSET $4`
	rows, err := r.db.QueryContext(ctx, stmt,
		int32(commonv1.Status_PUBLISHED), int32(commonv1.Visibility_PUBLIC), limit, offset,
	)
	if err != nil {
		return nil, fmt.Errorf("community content repository: list feed: %w", err)
	}
	defer rows.Close()
	return scanContents(rows)
}

func (r *Repository) ListByAuthor(ctx context.Context, filter domContent.ListFilter) ([]*domContent.Content, error) {
	limit, offset := normaliseLimitOffset(filter.Limit, filter.Offset)
	const stmt = `
		SELECT id, content_type, object_id, author_id, title, summary, visibility, status,
		       like_count, favorite_count, comment_count, view_count, created_at
		FROM community_content
		WHERE author_id = $1 AND status <> $2
		ORDER BY created_at DESC, id DESC
		LIMIT $3 OFFSET $4`
	rows, err := r.db.QueryContext(ctx, stmt, filter.AuthorID, int32(commonv1.Status_DELETED), limit, offset)
	if err != nil {
		return nil, fmt.Errorf("community content repository: list by author: %w", err)
	}
	defer rows.Close()
	return scanContents(rows)
}

func (r *Repository) CountByAuthor(ctx context.Context, authorID int64) (int64, error) {
	const stmt = `SELECT COUNT(*) FROM community_content WHERE author_id = $1 AND status <> $2`
	var count int64
	if err := r.db.QueryRowContext(ctx, stmt, authorID, int32(commonv1.Status_DELETED)).Scan(&count); err != nil {
		return 0, fmt.Errorf("community content repository: count by author: %w", err)
	}
	return count, nil
}

func (r *Repository) AddLikeCount(ctx context.Context, id int64, delta int64) error {
	return r.addContentCount(ctx, id, "like_count", delta)
}

func (r *Repository) AddFavoriteCount(ctx context.Context, id int64, delta int64) error {
	return r.addContentCount(ctx, id, "favorite_count", delta)
}

func (r *Repository) AddCommentCount(ctx context.Context, id int64, delta int64) error {
	return r.addContentCount(ctx, id, "comment_count", delta)
}

func (r *Repository) CreateComment(ctx context.Context, c *domComment.Comment) error {
	if err := c.Validate(); err != nil {
		return err
	}
	const stmt = `
		INSERT INTO community_comment (content_id, user_id, parent_id, body, status, created_at)
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING id`
	if err := r.db.QueryRowContext(ctx, stmt,
		c.ContentID, c.UserID, c.ParentID, c.Body, c.Status, c.CreatedAt,
	).Scan(&c.ID); err != nil {
		return fmt.Errorf("community comment repository: create: %w", err)
	}
	return nil
}

func (r *Repository) GetComment(ctx context.Context, id int64) (*domComment.Comment, error) {
	const stmt = `
		SELECT id, content_id, user_id, parent_id, body, status, created_at
		FROM community_comment
		WHERE id = $1 AND status <> $2`
	return scanComment(r.db.QueryRowContext(ctx, stmt, id, domComment.StatusDeleted))
}

func (r *Repository) ListByContent(ctx context.Context, filter domComment.ListFilter) ([]*domComment.Comment, error) {
	limit, offset := normaliseLimitOffset(filter.Limit, filter.Offset)
	const stmt = `
		SELECT id, content_id, user_id, parent_id, body, status, created_at
		FROM community_comment
		WHERE content_id = $1 AND status <> $2
		ORDER BY created_at ASC, id ASC
		LIMIT $3 OFFSET $4`
	rows, err := r.db.QueryContext(ctx, stmt, filter.ContentID, domComment.StatusDeleted, limit, offset)
	if err != nil {
		return nil, fmt.Errorf("community comment repository: list by content: %w", err)
	}
	defer rows.Close()
	var out []*domComment.Comment
	for rows.Next() {
		item, err := scanComment(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

func (r *Repository) DeleteComment(ctx context.Context, id int64) error {
	const stmt = `UPDATE community_comment SET status = $1 WHERE id = $2 AND status <> $1`
	res, err := r.db.ExecContext(ctx, stmt, domComment.StatusDeleted, id)
	if err != nil {
		return fmt.Errorf("community comment repository: delete: %w", err)
	}
	if affected, _ := res.RowsAffected(); affected == 0 {
		return communityErr.ErrCommentNotFound
	}
	return nil
}

func (r *Repository) AddLike(ctx context.Context, contentID, userID int64) (bool, error) {
	return r.addReaction(ctx, "community_content_like", contentID, userID)
}

func (r *Repository) RemoveLike(ctx context.Context, contentID, userID int64) (bool, error) {
	return r.removeReaction(ctx, "community_content_like", contentID, userID)
}

func (r *Repository) AddFavorite(ctx context.Context, contentID, userID int64) (bool, error) {
	return r.addReaction(ctx, "community_content_favorite", contentID, userID)
}

func (r *Repository) RemoveFavorite(ctx context.Context, contentID, userID int64) (bool, error) {
	return r.removeReaction(ctx, "community_content_favorite", contentID, userID)
}

func (r *Repository) addContentCount(ctx context.Context, id int64, column string, delta int64) error {
	stmt := fmt.Sprintf(`
		UPDATE community_content
		SET %s = GREATEST(%s + $1, 0)
		WHERE id = $2 AND status <> $3`, column, column)
	res, err := r.db.ExecContext(ctx, stmt, delta, id, int32(commonv1.Status_DELETED))
	if err != nil {
		return fmt.Errorf("community content repository: update count: %w", err)
	}
	if affected, _ := res.RowsAffected(); affected == 0 {
		return communityErr.ErrContentNotFound
	}
	return nil
}

func (r *Repository) addReaction(ctx context.Context, table string, contentID, userID int64) (bool, error) {
	stmt := fmt.Sprintf(`
		INSERT INTO %s (content_id, user_id)
		VALUES ($1, $2)
		ON CONFLICT (content_id, user_id) DO NOTHING`, table)
	res, err := r.db.ExecContext(ctx, stmt, contentID, userID)
	if err != nil {
		return false, fmt.Errorf("community reaction repository: add: %w", err)
	}
	affected, _ := res.RowsAffected()
	return affected > 0, nil
}

func (r *Repository) removeReaction(ctx context.Context, table string, contentID, userID int64) (bool, error) {
	stmt := fmt.Sprintf(`DELETE FROM %s WHERE content_id = $1 AND user_id = $2`, table)
	res, err := r.db.ExecContext(ctx, stmt, contentID, userID)
	if err != nil {
		return false, fmt.Errorf("community reaction repository: remove: %w", err)
	}
	affected, _ := res.RowsAffected()
	return affected > 0, nil
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanContent(row rowScanner) (*domContent.Content, error) {
	var (
		c             domContent.Content
		visibilityRaw int32
		statusRaw     int32
	)
	if err := row.Scan(
		&c.ID, &c.ContentType, &c.ObjectID, &c.AuthorID, &c.Title, &c.Summary,
		&visibilityRaw, &statusRaw,
		&c.LikeCount, &c.FavoriteCount, &c.CommentCount, &c.ViewCount, &c.CreatedAt,
	); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, communityErr.ErrContentNotFound
		}
		return nil, fmt.Errorf("community content repository: scan: %w", err)
	}
	c.Visibility = commonv1.Visibility(visibilityRaw)
	c.Status = commonv1.Status(statusRaw)
	return &c, nil
}

func scanContents(rows *sql.Rows) ([]*domContent.Content, error) {
	var out []*domContent.Content
	for rows.Next() {
		item, err := scanContent(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

func scanComment(row rowScanner) (*domComment.Comment, error) {
	var c domComment.Comment
	if err := row.Scan(&c.ID, &c.ContentID, &c.UserID, &c.ParentID, &c.Body, &c.Status, &c.CreatedAt); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, communityErr.ErrCommentNotFound
		}
		return nil, fmt.Errorf("community comment repository: scan: %w", err)
	}
	return &c, nil
}

func normaliseLimitOffset(limit, offset int) (int, int) {
	if limit <= 0 {
		limit = 20
	}
	if offset < 0 {
		offset = 0
	}
	return limit, offset
}
