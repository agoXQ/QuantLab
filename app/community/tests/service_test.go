package tests

import (
	"context"
	"errors"
	"testing"
	"time"

	commonv1 "github.com/agoXQ/QuantLab/api/common/v1"
	appCommunity "github.com/agoXQ/QuantLab/app/community/application/community"
	domContent "github.com/agoXQ/QuantLab/app/community/domain/content"
	communityErr "github.com/agoXQ/QuantLab/app/community/domain/errors"
	infraMemory "github.com/agoXQ/QuantLab/app/community/infrastructure/repository/memory"
)

func newCommunityService() appCommunity.Service {
	repo := infraMemory.NewRepository()
	now := time.Unix(1_700_000_000, 0)
	return appCommunity.NewService(appCommunity.Dependencies{
		Contents:  repo,
		Comments:  repo,
		Reactions: repo,
		Clock: func() time.Time {
			now = now.Add(time.Minute)
			return now
		},
	})
}

func createContent(t *testing.T, svc appCommunity.Service, authorID int64, title string) int64 {
	t.Helper()
	content, err := svc.CreateContent(context.Background(), appCommunity.CreateContentRequest{
		AuthorID:    authorID,
		ContentType: "strategy",
		ObjectID:    100 + authorID,
		Title:       title,
		Summary:     "summary",
	})
	if err != nil {
		t.Fatalf("create content: %v", err)
	}
	return content.ID
}

func TestCommunityService_FeedUsesLatestFirstCursor(t *testing.T) {
	ctx := context.Background()
	svc := newCommunityService()
	first := createContent(t, svc, 1, "first")
	second := createContent(t, svc, 1, "second")
	third := createContent(t, svc, 2, "third")

	page1, err := svc.GetFeed(ctx, appCommunity.PageRequest{Limit: 2})
	if err != nil {
		t.Fatalf("get feed page1: %v", err)
	}
	if len(page1.Items) != 2 || page1.Items[0].Content.ID != third || page1.Items[1].Content.ID != second {
		t.Fatalf("unexpected page1 order: %#v", page1.Items)
	}
	if !page1.Cursor.HasMore || page1.Cursor.NextCursor != "2" {
		t.Fatalf("unexpected page1 cursor: %#v", page1.Cursor)
	}

	page2, err := svc.GetFeed(ctx, appCommunity.PageRequest{Limit: 2, Cursor: page1.Cursor.NextCursor})
	if err != nil {
		t.Fatalf("get feed page2: %v", err)
	}
	if len(page2.Items) != 1 || page2.Items[0].Content.ID != first {
		t.Fatalf("unexpected page2: %#v", page2.Items)
	}
	if page2.Cursor.HasMore || page2.Cursor.NextCursor != "" {
		t.Fatalf("unexpected page2 cursor: %#v", page2.Cursor)
	}
}

func TestCommunityService_HidesNonPublicDetailsAndComments(t *testing.T) {
	ctx := context.Background()
	repo := infraMemory.NewRepository()
	svc := appCommunity.NewService(appCommunity.Dependencies{Contents: repo, Comments: repo, Reactions: repo})

	for _, item := range []domContent.Content{
		{Title: "private", Visibility: commonv1.Visibility_PRIVATE, Status: commonv1.Status_PUBLISHED},
		{Title: "draft", Visibility: commonv1.Visibility_PUBLIC, Status: commonv1.Status_DRAFT},
	} {
		item.AuthorID = 1
		item.ContentType = "post"
		if err := repo.Create(ctx, &item); err != nil {
			t.Fatalf("create %s content: %v", item.Title, err)
		}
		if _, err := svc.GetContent(ctx, item.ID); !errors.Is(err, communityErr.ErrContentNotFound) {
			t.Errorf("get %s content: got %v, want content not found", item.Title, err)
		}
		if _, err := svc.ListComments(ctx, item.ID, appCommunity.PageRequest{}); !errors.Is(err, communityErr.ErrContentNotFound) {
			t.Errorf("list comments for %s content: got %v, want content not found", item.Title, err)
		}
	}
}

func TestCommunityService_ReactionsAreIdempotent(t *testing.T) {
	ctx := context.Background()
	svc := newCommunityService()
	contentID := createContent(t, svc, 1, "strategy")

	if err := svc.LikeContent(ctx, 2, contentID); err != nil {
		t.Fatalf("like: %v", err)
	}
	if err := svc.LikeContent(ctx, 2, contentID); err != nil {
		t.Fatalf("like again: %v", err)
	}
	if err := svc.FavoriteContent(ctx, 2, contentID); err != nil {
		t.Fatalf("favorite: %v", err)
	}
	if err := svc.FavoriteContent(ctx, 2, contentID); err != nil {
		t.Fatalf("favorite again: %v", err)
	}
	content, err := svc.GetContent(ctx, contentID)
	if err != nil {
		t.Fatalf("get content: %v", err)
	}
	if content.LikeCount != 1 || content.FavoriteCount != 1 {
		t.Fatalf("unexpected reaction counts: likes=%d favorites=%d", content.LikeCount, content.FavoriteCount)
	}

	if err := svc.UnlikeContent(ctx, 2, contentID); err != nil {
		t.Fatalf("unlike: %v", err)
	}
	if err := svc.UnlikeContent(ctx, 2, contentID); err != nil {
		t.Fatalf("unlike again: %v", err)
	}
	if err := svc.UnfavoriteContent(ctx, 2, contentID); err != nil {
		t.Fatalf("unfavorite: %v", err)
	}
	if err := svc.UnfavoriteContent(ctx, 2, contentID); err != nil {
		t.Fatalf("unfavorite again: %v", err)
	}
	content, err = svc.GetContent(ctx, contentID)
	if err != nil {
		t.Fatalf("get content after remove: %v", err)
	}
	if content.LikeCount != 0 || content.FavoriteCount != 0 {
		t.Fatalf("unexpected reaction counts after remove: likes=%d favorites=%d", content.LikeCount, content.FavoriteCount)
	}
}

func TestCommunityService_CommentsAndDeleteOwnership(t *testing.T) {
	ctx := context.Background()
	svc := newCommunityService()
	contentID := createContent(t, svc, 1, "strategy")

	comment, err := svc.CreateComment(ctx, appCommunity.CreateCommentRequest{
		UserID:    2,
		ContentID: contentID,
		Body:      "nice strategy",
	})
	if err != nil {
		t.Fatalf("create comment: %v", err)
	}
	content, err := svc.GetContent(ctx, contentID)
	if err != nil {
		t.Fatalf("get content: %v", err)
	}
	if content.CommentCount != 1 {
		t.Fatalf("comment count = %d, want 1", content.CommentCount)
	}

	list, err := svc.ListComments(ctx, contentID, appCommunity.PageRequest{Limit: 10})
	if err != nil {
		t.Fatalf("list comments: %v", err)
	}
	if len(list.Comments) != 1 || list.Comments[0].ID != comment.ID {
		t.Fatalf("unexpected comments: %#v", list.Comments)
	}

	if err := svc.DeleteComment(ctx, 3, comment.ID); !errors.Is(err, communityErr.ErrForbidden) {
		t.Fatalf("delete by non-owner err = %v, want forbidden", err)
	}
	if err := svc.DeleteComment(ctx, 2, comment.ID); err != nil {
		t.Fatalf("delete by owner: %v", err)
	}
	content, err = svc.GetContent(ctx, contentID)
	if err != nil {
		t.Fatalf("get content after delete: %v", err)
	}
	if content.CommentCount != 0 {
		t.Fatalf("comment count after delete = %d, want 0", content.CommentCount)
	}
}

func TestCommunityService_ProfileAndUserContents(t *testing.T) {
	ctx := context.Background()
	svc := newCommunityService()
	_ = createContent(t, svc, 1, "a")
	second := createContent(t, svc, 1, "b")
	_ = createContent(t, svc, 2, "c")

	profile, err := svc.GetProfile(ctx, 1)
	if err != nil {
		t.Fatalf("get profile: %v", err)
	}
	if profile.ContentCount != 2 {
		t.Fatalf("content count = %d, want 2", profile.ContentCount)
	}
	contents, err := svc.ListUserContents(ctx, 1, appCommunity.PageRequest{Limit: 1})
	if err != nil {
		t.Fatalf("list user contents: %v", err)
	}
	if len(contents.Contents) != 1 || contents.Contents[0].ID != second {
		t.Fatalf("unexpected user contents: %#v", contents.Contents)
	}
	if !contents.Cursor.HasMore {
		t.Fatalf("expected has_more cursor")
	}
}
