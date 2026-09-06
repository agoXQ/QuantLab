// Package reaction defines idempotent user reactions to community content.
package reaction

import "context"

type Repository interface {
	AddLike(ctx context.Context, contentID, userID int64) (bool, error)
	RemoveLike(ctx context.Context, contentID, userID int64) (bool, error)
	AddFavorite(ctx context.Context, contentID, userID int64) (bool, error)
	RemoveFavorite(ctx context.Context, contentID, userID int64) (bool, error)
}
