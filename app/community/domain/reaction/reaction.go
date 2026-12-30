// Package reaction defines idempotent user reactions to community content.
package reaction

import (
	"context"
	"errors"
)

type Kind uint8

const (
	Like Kind = iota + 1
	Favorite
)

var ErrCounterMismatch = errors.New("community reaction count is inconsistent")

const (
	MaxBatchSize   = 100
	MaxSafeInteger = 1<<53 - 1
)

type State struct {
	ContentID                int64
	Available                bool
	Liked, Favorited         bool
	LikeCount, FavoriteCount int64
}

func ValidIDs(ids []int64) bool {
	if len(ids) == 0 || len(ids) > MaxBatchSize {
		return false
	}
	seen := make(map[int64]bool, len(ids))
	for _, id := range ids {
		if id <= 0 || id > MaxSafeInteger || seen[id] {
			return false
		}
		seen[id] = true
	}
	return true
}

type Repository interface {
	// States returns visible posts only. Absent and inaccessible posts are indistinguishable.
	States(ctx context.Context, userID int64, ids []int64) (map[int64]State, error)
	// SetReaction updates the caller's relation and its public count atomically.
	SetReaction(ctx context.Context, userID, contentID int64, kind Kind, active bool) error
}
