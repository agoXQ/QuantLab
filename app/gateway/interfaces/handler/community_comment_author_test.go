package handler

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"testing"

	communitypb "github.com/agoXQ/QuantLab/app/community/pb"
	"github.com/agoXQ/QuantLab/app/gateway/internal/svc"
	userpb "github.com/agoXQ/QuantLab/app/user/pb"
	"google.golang.org/grpc"
)

type commentUsers struct {
	userpb.UserServiceClient
	mu    sync.Mutex
	calls map[int64]int
}

func (u *commentUsers) BatchPublicAuthors(_ context.Context, req *userpb.AuthorIDs, _ ...grpc.CallOption) (*userpb.PublicAuthors, error) {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.calls[0]++
	for _, id := range req.UserIds {
		u.calls[id]++
	}
	return &userpb.PublicAuthors{Items: []*userpb.PublicAuthor{{UserId: 1, Name: " 昵称 ", Avatar: "https://example.com/avatar.png"}, {UserId: 2, Name: "fallback"}}}, nil
}
func TestCommunityCommentsIncludeOnlyPublicAuthorFields(t *testing.T) {
	users := &commentUsers{calls: make(map[int64]int)}
	h := &Handler{svc: &svc.ServiceContext{User: users}}
	items := h.communityCommentItems(context.Background(), []*communitypb.Comment{
		{Id: 9, UserId: 1, Body: "existing comment"}, {Id: 10, UserId: 1}, {Id: 11, UserId: 2}, {Id: 12, UserId: 3},
	})
	if items[0].Author == nil || items[0].Author.Name != "昵称" || items[0].Author.Avatar == "" ||
		items[1].Author != items[0].Author || items[2].Author == nil || items[2].Author.Name != "fallback" || items[3].Author.Name != "社区用户" || users.calls[0] != 1 {
		t.Fatalf("unexpected comment author resolution: %+v", items)
	}
	encoded, err := json.Marshal(items[0])
	if err != nil || !strings.Contains(string(encoded), `"user_id":1`) || !strings.Contains(string(encoded), "existing comment") || strings.Contains(string(encoded), "private@example.test") {
		t.Fatalf("unexpected comment payload: %s (%v)", encoded, err)
	}
	if users.calls[1] != 1 || users.calls[2] != 1 || users.calls[3] != 1 {
		t.Fatalf("expected one lookup per distinct commenter: %v", users.calls)
	}
}
