// Package postgres provides Community repository implementations backed by PostgreSQL.
package postgres

import (
	"context"
	"database/sql"
	"fmt"
)

const schemaSQL = `
CREATE TABLE IF NOT EXISTS community_content (
    id             BIGSERIAL PRIMARY KEY,
    content_type   VARCHAR(64)  NOT NULL,
    object_id      BIGINT       NOT NULL DEFAULT 0,
    author_id      BIGINT       NOT NULL,
    title          VARCHAR(256) NOT NULL,
    summary        TEXT         NOT NULL DEFAULT '',
    visibility     INT          NOT NULL DEFAULT 2,
    status         INT          NOT NULL DEFAULT 2,
    like_count     BIGINT       NOT NULL DEFAULT 0,
    favorite_count BIGINT       NOT NULL DEFAULT 0,
    comment_count  BIGINT       NOT NULL DEFAULT 0,
    view_count     BIGINT       NOT NULL DEFAULT 0,
    created_at     TIMESTAMPTZ  NOT NULL DEFAULT NOW()
);

ALTER TABLE community_content ADD COLUMN IF NOT EXISTS extra JSONB NOT NULL DEFAULT '{}';
CREATE INDEX IF NOT EXISTS idx_community_content_feed
    ON community_content (status, visibility, created_at DESC, id DESC);
CREATE INDEX IF NOT EXISTS idx_community_content_author
    ON community_content (author_id, created_at DESC, id DESC);

CREATE UNIQUE INDEX IF NOT EXISTS uq_community_prediction_author_forecast
    ON community_content (author_id, object_id) WHERE content_type = 'prediction' AND object_id > 0;

CREATE UNIQUE INDEX IF NOT EXISTS uq_community_stock_prediction_author_vote
    ON community_content (author_id, object_id) WHERE content_type = 'stock_prediction';

CREATE TABLE IF NOT EXISTS community_comment (
    id          BIGSERIAL PRIMARY KEY,
    content_id  BIGINT      NOT NULL REFERENCES community_content(id),
    user_id     BIGINT      NOT NULL,
    parent_id   BIGINT      NOT NULL DEFAULT 0,
    body        TEXT        NOT NULL,
    status      VARCHAR(32) NOT NULL DEFAULT 'active',
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_community_comment_content
    ON community_comment (content_id, created_at ASC, id ASC);
CREATE INDEX IF NOT EXISTS idx_community_comment_user
    ON community_comment (user_id, created_at DESC);

CREATE TABLE IF NOT EXISTS community_content_like (
    content_id BIGINT      NOT NULL REFERENCES community_content(id),
    user_id    BIGINT      NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (content_id, user_id)
);

CREATE INDEX IF NOT EXISTS idx_community_like_user
    ON community_content_like (user_id, created_at DESC);

CREATE TABLE IF NOT EXISTS community_content_favorite (
    content_id BIGINT      NOT NULL REFERENCES community_content(id),
    user_id    BIGINT      NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (content_id, user_id)
);

CREATE INDEX IF NOT EXISTS idx_community_favorite_user
    ON community_content_favorite (user_id, created_at DESC);
`

func EnsureSchema(ctx context.Context, db *sql.DB) error {
	if _, err := db.ExecContext(ctx, schemaSQL); err != nil {
		return fmt.Errorf("apply community schema: %w", err)
	}
	return nil
}
