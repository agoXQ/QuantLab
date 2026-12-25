package handler

import (
	"context"
	"net/http/httptest"
	"testing"

	bt "github.com/agoXQ/QuantLab/app/backtest/pb"
	gatewaysvc "github.com/agoXQ/QuantLab/app/gateway/internal/svc"
	"github.com/gin-gonic/gin"
	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"
)

func TestDeletionRequiresLogin(t *testing.T) {
	r := gin.New()
	NewHandler(&gatewaysvc.ServiceContext{}).registerBacktests(r.Group("/api/v1"))
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest("POST", "/api/v1/backtests/12/hide", nil))
	if w.Code != 401 {
		t.Fatalf("want 401, got %d", w.Code)
	}
}

type deletionClient struct {
	bt.BacktestServiceClient
	cancelled, hidden int64
	owner             string
	visible           bool
}

func (c *deletionClient) GetBacktest(_ context.Context, in *bt.GetBacktestRequest, _ ...grpc.CallOption) (*bt.GetBacktestResponse, error) {
	return &bt.GetBacktestResponse{Job: &bt.BacktestJob{Id: in.JobId, UserId: 7}}, nil
}
func (c *deletionClient) CancelBacktest(_ context.Context, in *bt.CancelBacktestRequest, _ ...grpc.CallOption) (*bt.CancelBacktestResponse, error) {
	c.cancelled = in.JobId
	return &bt.CancelBacktestResponse{}, nil
}
func (c *deletionClient) HideBacktest(ctx context.Context, in *bt.HideBacktestRequest, _ ...grpc.CallOption) (*bt.HideBacktestResponse, error) {
	md, _ := metadata.FromOutgoingContext(ctx)
	c.owner = md.Get("x-user-id")[0]
	c.hidden = in.JobId
	return &bt.HideBacktestResponse{}, nil
}
func (c *deletionClient) ListBacktests(_ context.Context, in *bt.ListBacktestsRequest, _ ...grpc.CallOption) (*bt.ListBacktestsResponse, error) {
	c.visible = in.VisibleOnly
	return &bt.ListBacktestsResponse{}, nil
}

func TestDeletionRoutes(t *testing.T) {
	r := gin.New()
	r.Use(func(c *gin.Context) { c.Set("gateway_caller_id", int64(7)) })
	client := &deletionClient{}
	NewHandler(&gatewaysvc.ServiceContext{Backtest: client}).registerBacktests(r.Group("/api/v1"))
	call := func(method, path string, want int) {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(method, "/api/v1/backtests"+path, nil))
		if w.Code != want {
			t.Fatalf("%s %s: got %d", method, path, w.Code)
		}
	}
	call("DELETE", "/11", 204)
	if client.cancelled != 11 || client.hidden != 0 {
		t.Fatal("cancel changed visibility")
	}
	call("POST", "/12/hide", 204)
	if client.cancelled != 11 || client.hidden != 12 || client.owner != "7" {
		t.Fatal("hide changed cancellation or lost identity")
	}
	call("GET", "?visible_only=1", 200)
	if !client.visible {
		t.Fatal("visible filter dropped")
	}
	call("GET", "", 200)
	if client.visible {
		t.Fatal("legacy query changed")
	}
}
