package tests

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	common "github.com/agoXQ/QuantLab/api/common/v1"
	app "github.com/agoXQ/QuantLab/app/community/application/community"
	comment "github.com/agoXQ/QuantLab/app/community/domain/comment"
	d "github.com/agoXQ/QuantLab/app/community/domain/content"
	errs "github.com/agoXQ/QuantLab/app/community/domain/errors"
	"github.com/agoXQ/QuantLab/app/community/domain/reaction"
	"github.com/agoXQ/QuantLab/app/community/infrastructure/repository/memory"
	"github.com/agoXQ/QuantLab/app/community/infrastructure/repository/postgres"
	"github.com/agoXQ/QuantLab/app/community/testfixture"
)

type communityRepo interface {
	d.Repository
	comment.Repository
	reaction.Repository
}

func TestBoardRepositories(t *testing.T) {
	t.Run("memory", func(t *testing.T) { exerciseBoard(t, memory.NewRepository()) })
	t.Run("postgres", func(t *testing.T) {
		db := testfixture.ReactionDB(t)
		if _, err := db.Exec("ALTER TABLE community_content DROP COLUMN extra;INSERT INTO community_content(content_type,author_id,title) VALUES('post',2,'old')"); err != nil {
			t.Fatal(err)
		}
		for i := 0; i < 2; i++ {
			if err := postgres.EnsureSchema(t.Context(), db); err != nil {
				t.Fatal(err)
			}
		}
		exerciseBoard(t, postgres.NewRepository(db))
	})
}

func exerciseBoard(t *testing.T, r communityRepo) {
	ctx := t.Context()
	now := time.Date(2027, 1, 1, 15, 59, 59, 999999999, time.UTC)
	s := app.NewService(app.Dependencies{Contents: r, Comments: r, Reactions: r, Clock: func() time.Time { return now }})
	extra := d.Extra{V: 1, Tags: []string{"均线", "趋势", "回调"}}
	for i := 0; i < 41; i++ {
		req := app.CreateContentRequest{AuthorID: 1, Title: "post", ContentType: "formula", ExtraJSON: extra.Encode()}
		if i >= 21 {
			req.ContentType = "other"
			req.AuthorID = 2
			req.ExtraJSON = ""
		}
		if _, err := s.CreateContent(ctx, req); err != nil {
			t.Fatal(err)
		}
	}
	q := app.BoardRequest{Board: "formula", Scope: "mine", Viewer: 1, Limit: 20}
	page, err := s.ListBoardFeed(ctx, q)
	if err != nil || len(page.Items) != 20 || !page.Cursor.HasMore {
		t.Fatal(err, page)
	}
	last := page.Items[19].Content
	if x := d.Decode(last.ExtraJSON); len(x.Tags) != 3 || x.Tags[1] != "趋势" {
		t.Fatal(x)
	}
	q.Cursor = page.Cursor.NextCursor
	q.Viewer = 2
	if _, err = s.ListBoardFeed(ctx, q); err == nil {
		t.Fatal("cursor reused across accounts")
	}
	q.Viewer = 1
	if _, err = s.ContentState(ctx, 1, last.ID, 0, true); err != nil {
		t.Fatal(err)
	}
	page, err = s.ListBoardFeed(ctx, q)
	if err != nil || len(page.Items) != 1 || page.Cursor.HasMore || page.Items[0].Content.ID != last.ID-1 {
		t.Fatal(page, err)
	}
	if err = r.Create(ctx, &d.Content{AuthorID: 1, ContentType: "formula", Title: "private", Visibility: common.Visibility_PRIVATE, CreatedAt: now}); err != nil {
		t.Fatal(err)
	}
	if count, err := r.CountByAuthor(ctx, 1); err != nil || count != 20 {
		t.Fatal(count, err)
	}
	q.Cursor = ""
	q.Limit = 100
	page, err = s.ListBoardFeed(ctx, q)
	if err != nil || len(page.Items) != 20 {
		t.Fatal(err)
	}
	id := page.Items[0].Content.ID
	raceDelete(t, ctx, r, s, id)
	req := app.CreateContentRequest{ContentType: d.StockPredictionType, AuthorID: 1, ObjectID: 20270101000001, Title: "a", Summary: "x", ExtraJSON: d.Extra{V: 1, Stock: &d.StockShare{Date: "2027-01-01", Code: "000001", Name: "测试", Direction: "up", Reason: "a\nb"}}.Encode()}
	post, err := s.CreateContent(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	saved, err := s.GetContent(ctx, post.ID)
	if err != nil || d.Decode(saved.ExtraJSON).Stock.Reason != "a\nb" {
		t.Fatal(err)
	}
	if _, err = s.ContentState(ctx, 1, post.ID, 0, true); err != nil {
		t.Fatal(err)
	}
	if _, err = s.CreateContent(ctx, req); !errors.Is(err, errs.ErrRemoved) {
		t.Fatal(err)
	}
	now = now.Add(time.Nanosecond)
	if _, err = s.CreateContent(ctx, req); !errors.Is(err, errs.ErrClosed) {
		t.Fatal(err)
	}
}

func raceDelete(t *testing.T, ctx context.Context, r communityRepo, s app.Service, id int64) {
	var wg sync.WaitGroup
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := s.CreateComment(ctx, app.CreateCommentRequest{UserID: 2, ContentID: id, Body: "test"}); err != nil && !errors.Is(err, errs.ErrContentNotFound) {
				t.Error(err)
			}
		}()
	}
	if _, err := s.ContentState(ctx, 1, id, 0, true); err != nil {
		t.Fatal(err)
	}
	wg.Wait()
	if _, err := s.ListComments(ctx, id, app.PageRequest{}); !errors.Is(err, errs.ErrContentNotFound) {
		t.Fatal(err)
	}
	if err := s.LikeContent(ctx, 1, id); !errors.Is(err, errs.ErrContentNotFound) {
		t.Fatal(err)
	}
}
