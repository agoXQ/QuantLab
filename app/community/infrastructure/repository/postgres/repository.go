package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/lib/pq"

	commonv1 "github.com/agoXQ/QuantLab/api/common/v1"
	domComment "github.com/agoXQ/QuantLab/app/community/domain/comment"
	domContent "github.com/agoXQ/QuantLab/app/community/domain/content"
	communityErr "github.com/agoXQ/QuantLab/app/community/domain/errors"
	"github.com/agoXQ/QuantLab/app/community/domain/reaction"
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
			like_count, favorite_count, comment_count, view_count, created_at, extra
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, COALESCE(NULLIF($13,''),'{}')::jsonb)`
	switch c.ContentType {
	case domContent.StockPredictionType:
		stmt += ` ON CONFLICT (author_id, object_id) WHERE content_type = 'stock_prediction'
            DO UPDATE SET object_id = EXCLUDED.object_id WHERE community_content.status<>4`
	case domContent.PredictionType:
		stmt += ` ON CONFLICT (author_id, object_id) WHERE content_type = 'prediction' AND object_id > 0
            DO UPDATE SET object_id = EXCLUDED.object_id WHERE community_content.status<>4`
	}
	stmt += " RETURNING id"
	if err := r.db.QueryRowContext(ctx, stmt,
		c.ContentType, c.ObjectID, c.AuthorID, c.Title, c.Summary,
		int32(c.Visibility), int32(c.Status),
		c.LikeCount, c.FavoriteCount, c.CommentCount, c.ViewCount, c.CreatedAt, c.ExtraJSON,
	).Scan(&c.ID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return communityErr.ErrRemoved
		}
		return fmt.Errorf("community content repository: create: %w", err)
	}
	return nil
}

func (r *Repository) Get(ctx context.Context, id int64) (*domContent.Content, error) {
	const stmt = `
		SELECT id, content_type, object_id, author_id, title, summary, visibility, status,
		       like_count, favorite_count, comment_count, view_count, created_at, extra
		FROM community_content
		WHERE id = $1 AND status <> $2`
	return scanContent(r.db.QueryRowContext(ctx, stmt, id, int32(commonv1.Status_DELETED)))
}

func (r *Repository) ListFeed(ctx context.Context, filter domContent.ListFilter) ([]*domContent.Content, error) {
	limit, offset := normaliseLimitOffset(filter.Limit, filter.Offset)
	const stmt = `
		SELECT id, content_type, object_id, author_id, title, summary, visibility, status,
		       like_count, favorite_count, comment_count, view_count, created_at, extra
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
		       like_count, favorite_count, comment_count, view_count, created_at, extra
		FROM community_content
		WHERE author_id = $1 AND status = $2 AND visibility=2
		ORDER BY created_at DESC, id DESC
		LIMIT $3 OFFSET $4`
	rows, err := r.db.QueryContext(ctx, stmt, filter.AuthorID, int32(commonv1.Status_PUBLISHED), limit, offset)
	if err != nil {
		return nil, fmt.Errorf("community content repository: list by author: %w", err)
	}
	defer rows.Close()
	return scanContents(rows)
}

func (r *Repository) CountByAuthor(ctx context.Context, authorID int64) (int64, error) {
	const stmt = `SELECT COUNT(*) FROM community_content WHERE author_id = $1 AND status = $2 AND visibility=2`
	var count int64
	if err := r.db.QueryRowContext(ctx, stmt, authorID, int32(commonv1.Status_PUBLISHED)).Scan(&count); err != nil {
		return 0, fmt.Errorf("community content repository: count by author: %w", err)
	}
	return count, nil
}

func lockRoot(ctx context.Context, tx *sql.Tx, id int64) error {
	var ok bool
	err := tx.QueryRowContext(ctx, "SELECT status=2 AND visibility=2 FROM community_content WHERE id=$1 FOR UPDATE", id).Scan(&ok)
	if err == sql.ErrNoRows || err == nil && !ok {
		return communityErr.ErrContentNotFound
	}
	return err
}
func (r *Repository) CreateComment(ctx context.Context, c *domComment.Comment) error {
	if err := c.Validate(); err != nil {
		return err
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err = lockRoot(ctx, tx, c.ContentID); err != nil {
		return err
	}
	if c.ParentID != 0 {
		var ok bool
		if err = tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM community_comment WHERE id=$1 AND content_id=$2 AND status<>$3)", c.ParentID, c.ContentID, domComment.StatusDeleted).Scan(&ok); err != nil {
			return err
		}
		if !ok {
			return communityErr.ErrInvalidComment
		}
	}
	err = tx.QueryRowContext(ctx, `INSERT INTO community_comment(content_id,user_id,parent_id,body,status,created_at) VALUES($1,$2,$3,$4,$5,$6) RETURNING id`, c.ContentID, c.UserID, c.ParentID, c.Body, c.Status, c.CreatedAt).Scan(&c.ID)
	if err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, "UPDATE community_content SET comment_count=comment_count+1 WHERE id=$1", c.ContentID); err != nil {
		return err
	}
	return tx.Commit()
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
		WHERE content_id = $1 AND status <> $2 AND EXISTS(SELECT 1 FROM community_content WHERE id=$1 AND status=2 AND visibility=2)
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

func (r *Repository) DeleteComment(ctx context.Context, id, user int64) error {
	c, err := r.GetComment(ctx, id)
	if err != nil {
		return err
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err = lockRoot(ctx, tx, c.ContentID); err != nil {
		return err
	}
	res, err := tx.ExecContext(ctx, "UPDATE community_comment SET status=$1 WHERE id=$2 AND user_id=$3 AND content_id=$4 AND status<>$1", domComment.StatusDeleted, id, user, c.ContentID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return communityErr.ErrCommentNotFound
	}
	if _, err = tx.ExecContext(ctx, "UPDATE community_content SET comment_count=GREATEST(comment_count-1,0) WHERE id=$1", c.ContentID); err != nil {
		return err
	}
	return tx.Commit()
}

// Lock the post first so visibility changes and all reaction writers use the same serialization point.
func (r *Repository) SetReaction(ctx context.Context, userID, contentID int64, kind reaction.Kind, active bool) error {
	var table, column string
	switch kind {
	case reaction.Like:
		table, column = "community_content_like", "like_count"
	case reaction.Favorite:
		table, column = "community_content_favorite", "favorite_count"
	default:
		return communityErr.ErrInvalidContent
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var id int64
	err = tx.QueryRowContext(ctx, `SELECT id FROM community_content
        WHERE id=$1 AND status=$2 AND visibility=$3 FOR UPDATE`,
		contentID, commonv1.Status_PUBLISHED, commonv1.Visibility_PUBLIC).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return communityErr.ErrContentNotFound
	}
	if err != nil {
		return err
	}

	stmt, delta := "DELETE FROM "+table+" WHERE content_id=$1 AND user_id=$2", -1
	if active {
		stmt, delta = "INSERT INTO "+table+" (content_id,user_id) VALUES ($1,$2) ON CONFLICT (content_id,user_id) DO NOTHING", 1
	}
	res, err := tx.ExecContext(ctx, stmt, id, userID)
	if err != nil {
		return err
	}
	changed, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if changed > 0 {
		update := fmt.Sprintf("UPDATE community_content SET %[1]s=%[1]s+$1 WHERE id=$2 AND %[1]s+$1>=0", column)
		res, err = tx.ExecContext(ctx, update, delta, id)
		if err != nil {
			return err
		}
		n, err := res.RowsAffected()
		if err != nil {
			return err
		}
		if n != 1 {
			return reaction.ErrCounterMismatch
		}
	}
	return tx.Commit()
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
		&c.LikeCount, &c.FavoriteCount, &c.CommentCount, &c.ViewCount, &c.CreatedAt, &c.ExtraJSON,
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

// A single statement keeps both counters and viewer flags on the same committed snapshot.
func (r *Repository) States(ctx context.Context, userID int64, ids []int64) (map[int64]reaction.State, error) {
	const stmt = `SELECT c.id, c.like_count, c.favorite_count,
        EXISTS (SELECT 1 FROM community_content_like l WHERE l.content_id=c.id AND l.user_id=$1),
        EXISTS (SELECT 1 FROM community_content_favorite f WHERE f.content_id=c.id AND f.user_id=$1)
        FROM community_content c
        WHERE c.id=ANY($2::bigint[]) AND c.status=$3 AND c.visibility=$4`
	rows, err := r.db.QueryContext(ctx, stmt, userID, pq.Array(ids), commonv1.Status_PUBLISHED, commonv1.Visibility_PUBLIC)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make(map[int64]reaction.State, len(ids))
	for rows.Next() {
		var id int64
		var s reaction.State
		if err := rows.Scan(&id, &s.LikeCount, &s.FavoriteCount, &s.Liked, &s.Favorited); err != nil {
			return nil, err
		}
		result[id] = s
	}
	return result, rows.Err()
}

func (r *Repository) ListBoard(ctx context.Context, f domContent.BoardFilter) ([]*domContent.Content, error) {
	query := `SELECT id,content_type,object_id,author_id,title,summary,visibility,status,like_count,favorite_count,comment_count,view_count,created_at,extra FROM community_content WHERE status=2 AND visibility=2`
	args := []any{f.Limit}
	param := func(v any) string { args = append(args, v); return fmt.Sprintf("$%d", len(args)) }
	if f.Author != 0 {
		query += " AND author_id=" + param(f.Author)
	}
	if len(f.Types) > 0 {
		query += " AND "
		if f.Exclude {
			query += "NOT "
		}
		query += "(content_type=ANY(" + param(pq.Array(f.Types)) + "))"
	}
	if len(f.IDs) > 0 {
		query += " AND id=ANY(" + param(pq.Array(f.IDs)) + ")"
	}
	if f.ID > 0 {
		query += " AND (created_at,id)<(" + param(f.Before) + "," + param(f.ID) + ")"
	}
	rows, err := r.db.QueryContext(ctx, query+" ORDER BY created_at DESC,id DESC LIMIT $1", args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanContents(rows)
}
func (r *Repository) ContentState(ctx context.Context, user, id, object int64, remove bool) (domContent.State, error) {
	var state domContent.State
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return state, err
	}
	defer tx.Rollback()
	q := "SELECT id,author_id,status=4,status=2 AND visibility=2 FROM community_content WHERE "
	args := []any{id}
	if object > 0 {
		q += "content_type='stock_prediction' AND author_id=$1 AND object_id=$2"
		args = []any{user, object}
	} else {
		q += "id=$1"
	}
	if remove {
		q += " FOR UPDATE"
	}
	var owner int64
	var visible bool
	err = tx.QueryRowContext(ctx, q, args...).Scan(&state.ID, &owner, &state.Deleted, &visible)
	if err == sql.ErrNoRows {
		if object > 0 {
			return state, nil
		}
		return state, communityErr.ErrContentNotFound
	}
	if err != nil {
		return state, err
	}
	if owner != user && remove {
		return state, communityErr.ErrForbidden
	}
	if owner != user || !visible && !state.Deleted {
		return state, communityErr.ErrContentNotFound
	}
	if remove && !state.Deleted {
		if _, err = tx.ExecContext(ctx, "UPDATE community_content SET status=4 WHERE id=$1", id); err != nil {
			return state, err
		}
		state.Deleted = true
	}
	return state, tx.Commit()
}
