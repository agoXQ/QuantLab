package handler

import (
	"context"
	"github.com/agoXQ/QuantLab/app/gateway/internal/svc"
	"github.com/agoXQ/QuantLab/app/mcp/pb"
	user "github.com/agoXQ/QuantLab/app/user/pb"
	"github.com/gin-gonic/gin"
	"google.golang.org/grpc"
	"net/http/httptest"
	"strings"
	"testing"
)

type mockQuotaUser struct {
	user.UserServiceClient
	active int32
	calls  int
}

func (m *mockQuotaUser) GetUser(context.Context, *user.GetUserRequest, ...grpc.CallOption) (*user.GetUserResponse, error) {
	return &user.GetUserResponse{User: &user.User{Id: 7, Status: m.active}}, nil
}
func (m *mockQuotaUser) ResolveQuotaTarget(_ context.Context, r *user.QuotaEmail, _ ...grpc.CallOption) (*user.QuotaTarget, error) {
	if r.Email != "a@example.com" {
		panic("email must be normalized")
	}
	m.calls++
	return &user.QuotaTarget{Id: 123}, nil
}

type mockQuotaControl struct {
	pb.MCPControlClient
	last *pb.QuotaRequest
}

func (m *mockQuotaControl) ManageQuota(_ context.Context, r *pb.QuotaRequest, _ ...grpc.CallOption) (*pb.QuotaView, error) {
	m.last = r
	return &pb.QuotaView{Limit: 20}, nil
}
func TestQuotaAdminBoundaries(t *testing.T) {
	t.Setenv("MCP_QUOTA_ADMIN_ID", "7")
	u := &mockQuotaUser{active: 1}
	m := new(mockQuotaControl)
	r := gin.New()
	actor := int64(6)
	r.Use(func(c *gin.Context) { c.Set("gateway_caller_id", actor) })
	NewHandler(&svc.ServiceContext{User: u}).mountQuota(r.Group(""), m, "https://ql.example")
	call := func(origin, id string, want int) {
		w := httptest.NewRecorder()
		req := httptest.NewRequest("POST", "/mcp/quota-admin/update", strings.NewReader(`{"email":" A@EXAMPLE.COM ","mode":"reset","reason":"standard","version":"0","id":"`+id+`"}`))
		req.Header.Set("Origin", origin)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-QuantLab-Control", "1")
		r.ServeHTTP(w, req)
		if w.Code != want {
			t.Fatal(w.Code, w.Body.String())
		}
	}
	call("https://ql.example", "123", 403)
	actor = 7
	call("https://bad.example", "123", 403)
	u.active = 2
	call("https://ql.example", "123", 403)
	if u.calls != 0 {
		t.Fatal("lookup before authorization")
	}
	u.active = 1
	call("https://ql.example", "124", 409)
	if m.last != nil {
		t.Fatal("wrote to reassigned target")
	}
	call("https://ql.example", "123", 200)
	if m.last.Actor != 7 || m.last.Target != 123 || m.last.Mode != "reset" {
		t.Fatal(m.last)
	}
}

func (m *mockQuotaControl) GetMyQuota(_ context.Context, in *pb.Subject, _ ...grpc.CallOption) (*pb.QuotaView, error) {
	m.last = &pb.QuotaRequest{Actor: in.Owner}
	return &pb.QuotaView{Limit: 20, Used: 5, Remaining: 15, Source: "default", Version: 25}, nil
}

func TestMyQuota(t *testing.T) {
	u := &mockQuotaUser{active: 1}
	m := new(mockQuotaControl)
	r := gin.New()
	actor := int64(0)
	r.Use(func(c *gin.Context) { c.Set("gateway_caller_id", actor) })
	NewHandler(&svc.ServiceContext{User: u}).mountQuota(r.Group(""), m, "https://ql.example")
	call := func(want int) string {
		t.Helper()
		w := httptest.NewRecorder()
		req := httptest.NewRequest("GET", "/mcp/quota?owner=100", nil)
		req.Header.Set("X-User-Id", "100")
		r.ServeHTTP(w, req)
		if w.Code != want {
			t.Fatalf("expected %d, got %d", want, w.Code)
		}
		if w.Header().Get("Cache-Control") != "no-store" {
			t.Fatal("cacheable quota")
		}
		return w.Body.String()
	}
	call(401)
	actor = 7
	u.active = 2
	call(403)
	if m.last != nil {
		t.Fatal("read quota before authorization")
	}
	u.active = 1
	body := call(200)
	if m.last.Actor != 7 || !strings.Contains(body, `"remaining":15`) || strings.Contains(body, "version") {
		t.Fatal(body, m.last)
	}
}
