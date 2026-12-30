package tests

import (
	"errors"
	"testing"

	communityErr "github.com/agoXQ/QuantLab/app/community/domain/errors"
	"github.com/agoXQ/QuantLab/app/community/domain/reaction"
)

func TestCommunityReactionsMemory(t *testing.T) {
	ctx := t.Context()
	svc := newCommunityService()
	id := createContent(t, svc, 9, "reactions")
	if _, err := svc.BatchGetReactions(ctx, 0, []int64{id}); !errors.Is(err, communityErr.ErrInvalidUserID) {
		t.Fatalf("guest: %v", err)
	}
	for _, ids := range [][]int64{nil, {0}, {-1}, {id, id}, {reaction.MaxSafeInteger + 1}} {
		if _, err := svc.BatchGetReactions(ctx, 1, ids); !errors.Is(err, communityErr.ErrInvalidContentID) {
			t.Fatalf("bad ids %v: %v", ids, err)
		}
	}
	if err := svc.LikeContent(ctx, 2, id); err != nil {
		t.Fatal(err)
	}
	if err := svc.FavoriteContent(ctx, 1, id); err != nil {
		t.Fatal(err)
	}
	for _, user := range []int64{1, 2} {
		states, err := svc.BatchGetReactions(ctx, user, []int64{id + 1, id})
		if err != nil || len(states) != 2 {
			t.Fatalf("read: %v %v", states, err)
		}
		if states[0] != (reaction.State{ContentID: id + 1}) || states[1] != (reaction.State{
			ContentID: id, Available: true, Liked: user == 2, Favorited: user == 1, LikeCount: 1, FavoriteCount: 1,
		}) {
			t.Fatalf("viewer %d: %v", user, states)
		}
	}
}
