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

func (u *commentUsers) GetUser(_ context.Context, req *userpb.GetUserRequest, _ ...grpc.CallOption) (*userpb.GetUserResponse, error) {
	u.mu.Lock()
	u.calls[req.UserId]++
	u.mu.Unlock()
	switch req.UserId {
	case 1:
		return &userpb.GetUserResponse{User: &userpb.User{Username: "account", Nickname: " 昵称 ", Avatar: "https://example.com/avatar.png", Email: "private@example.test"}}, nil
	case 2:
		return &userpb.GetUserResponse{User: &userpb.User{Username: "fallback"}}, nil
	default:
		return &userpb.GetUserResponse{}, nil
	}
}

func TestCommunityCommentsIncludeOnlyPublicAuthorFields(t *testing.T) {
	users := &commentUsers{calls: make(map[int64]int)}
	h := &Handler{svc: &svc.ServiceContext{User: users}}
	items := h.communityCommentItems(context.Background(), []*communitypb.Comment{
		{Id: 9, UserId: 1, Body: "existing comment"}, {Id: 10, UserId: 1}, {Id: 11, UserId: 2}, {Id: 12, UserId: 3},
	})
	if items[0].Author == nil || items[0].Author.Name != "昵称" || items[0].Author.Avatar == "" ||
		items[1].Author != items[0].Author || items[2].Author == nil || items[2].Author.Name != "fallback" || items[3].Author != nil {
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
