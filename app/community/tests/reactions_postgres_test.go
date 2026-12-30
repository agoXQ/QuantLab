package tests

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	common "github.com/agoXQ/QuantLab/api/common/v1"
	community "github.com/agoXQ/QuantLab/app/community/application/community"
	communityErr "github.com/agoXQ/QuantLab/app/community/domain/errors"
	"github.com/agoXQ/QuantLab/app/community/infrastructure/repository/postgres"
	"github.com/agoXQ/QuantLab/app/community/testfixture"
)

func TestReactionAtomicPostgres(t *testing.T) {
	db := testfixture.ReactionDB(t)
	repo := postgres.NewRepository(db)
	svc := community.NewService(community.Dependencies{Contents: repo, Reactions: repo, Comments: repo})
	ctx := t.Context()
	id := createContent(t, svc, 9, "transaction")
	exec := func(stmt string, args ...any) {
		t.Helper()
		if _, err := db.ExecContext(ctx, stmt, args...); err != nil {
			t.Fatal(err)
		}
	}
	check := func(likes, favorites int) {
		t.Helper()
		var got [5]int
		err := db.QueryRowContext(ctx, `SELECT like_count,favorite_count,comment_count,
        (SELECT count(*) FROM community_content_like WHERE content_id=$1),
        (SELECT count(*) FROM community_content_favorite WHERE content_id=$1)
        FROM community_content WHERE id=$1`, id).Scan(&got[0], &got[1], &got[2], &got[3], &got[4])
		if err != nil {
			t.Fatal(err)
		}
		if want := [5]int{likes, favorites, 1, likes, favorites}; got != want {
			t.Fatalf("counts/relations = %v, want %v", got, want)
		}
	}
	exec("UPDATE community_content SET comment_count=1 WHERE id=$1", id)
	exec("ALTER TABLE community_content ADD CONSTRAINT reject_count CHECK (favorite_count=0)")
	if err := svc.FavoriteContent(ctx, 1, id); err == nil {
		t.Fatal("expected injected failure updating counter")
	}
	check(0, 0)
	exec("ALTER TABLE community_content DROP CONSTRAINT reject_count")
	if err := svc.FavoriteContent(ctx, 2, id); err != nil {
		t.Fatal(err)
	}
	check(0, 1)
	concurrent := func(write func(context.Context, int64, int64) error) {
		var wg sync.WaitGroup
		for i := range 12 {
			wg.Go(func() {
				if err := write(ctx, int64(1+i%2), id); err != nil {
					t.Error(err)
				}
			})
		}
		wg.Wait()
	}
	concurrent(svc.FavoriteContent)
	concurrent(svc.LikeContent)
	check(2, 2)
	exec("ALTER TABLE community_content ADD CONSTRAINT reject_decrement CHECK (like_count=2)")
	if err := svc.UnlikeContent(ctx, 1, id); err == nil {
		t.Fatal("expected injected failure decrementing counter")
	}
	check(2, 2)
	exec("ALTER TABLE community_content DROP CONSTRAINT reject_decrement")
	concurrent(svc.UnlikeContent)
	check(0, 2)
	concurrent(svc.UnfavoriteContent)
	check(0, 0)
	exec("INSERT INTO community_content_like(content_id,user_id) VALUES ($1,1)", id)
	if err := svc.UnlikeContent(ctx, 1, id); err == nil {
		t.Fatal("count underflow must fail")
	}
	exec("UPDATE community_content SET like_count=1 WHERE id=$1", id)
	check(1, 0)
	for _, state := range [][2]int32{{int32(common.Status_PUBLISHED), int32(common.Visibility_PRIVATE)}, {int32(common.Status_DELETED), int32(common.Visibility_PUBLIC)}} {
		exec("UPDATE community_content SET status=$1,visibility=$2 WHERE id=$3", state[0], state[1], id)
		for _, write := range []func(context.Context, int64, int64) error{svc.LikeContent, svc.UnlikeContent, svc.FavoriteContent, svc.UnfavoriteContent} {
			if err := write(ctx, 1, id); !errors.Is(err, communityErr.ErrContentNotFound) {
				t.Fatalf("invisible content: %v", err)
			}
		}
		check(1, 0)
	}
}

// Readers must see the last committed snapshot while a post is locked by a writer.
func TestReactionsPostgresCommittedSnapshot(t *testing.T) {
	db := testfixture.ReactionDB(t)
	repo := postgres.NewRepository(db)
	svc := community.NewService(community.Dependencies{Contents: repo, Reactions: repo, Comments: repo})
	id := createContent(t, svc, 42, "uncommitted like")
	tx, err := db.BeginTx(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if _, err = tx.Exec("UPDATE community_content SET like_count=1 WHERE id=$1", id); err != nil {
		t.Fatal(err)
	}
	if _, err = tx.Exec("INSERT INTO community_content_like(content_id,user_id) VALUES ($1,42)", id); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	check := func(committed bool, count int64) {
		t.Helper()
		states, err := svc.BatchGetReactions(ctx, 42, []int64{id})
		if err != nil || len(states) != 1 || states[0].Liked != committed || states[0].LikeCount != count {
			t.Fatalf("snapshot: %+v (%v)", states, err)
		}
	}
	check(false, 0)
	if err = tx.Commit(); err != nil {
		t.Fatal(err)
	}
	check(true, 1)
}
