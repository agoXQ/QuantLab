package handler

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	backtestpb "github.com/agoXQ/QuantLab/app/backtest/pb"
	"github.com/agoXQ/QuantLab/app/gateway/internal/svc"
	strategypb "github.com/agoXQ/QuantLab/app/strategy/pb"
	userpb "github.com/agoXQ/QuantLab/app/user/pb"
	"github.com/gin-gonic/gin"
	"google.golang.org/grpc"
)

type profileUserClient struct{ userpb.UserServiceClient }

func (profileUserClient) GetProfile(context.Context, *userpb.GetProfileRequest, ...grpc.CallOption) (*userpb.GetProfileResponse, error) {
	return &userpb.GetProfileResponse{
		User:           &userpb.User{Id: 7, Username: "alice"},
		FollowerCount:  5,
		FollowingCount: 6,
		// Simulate stale materialized counters caused by disabled event sync.
		StrategyCount: 0,
		BacktestCount: 0,
	}, nil
}

type profileStrategyClient struct {
	strategypb.StrategyServiceClient
}

func (profileStrategyClient) CountStrategies(context.Context, *strategypb.CountStrategiesRequest, ...grpc.CallOption) (*strategypb.CountStrategiesResponse, error) {
	return &strategypb.CountStrategiesResponse{Count: 3}, nil
}

type profileBacktestClient struct {
	backtestpb.BacktestServiceClient
}

func (profileBacktestClient) CountBacktests(context.Context, *backtestpb.CountBacktestsRequest, ...grpc.CallOption) (*backtestpb.CountBacktestsResponse, error) {
	return &backtestpb.CountBacktestsResponse{Count: 4}, nil
}

func TestUserProfileUsesLiveSourceCounts(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	h := NewHandler(&svc.ServiceContext{
		User:     profileUserClient{},
		Strategy: profileStrategyClient{},
		Backtest: profileBacktestClient{},
	})
	h.registerUsers(router.Group("/api/v1"))

	req := httptest.NewRequest(http.MethodGet, "/api/v1/users/7/profile", nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, body=%s", w.Code, w.Body.String())
	}
	var envelope struct {
		Data struct {
			FollowerCount  int64 `json:"follower_count"`
			FollowingCount int64 `json:"following_count"`
			StrategyCount  int64 `json:"strategy_count"`
			BacktestCount  int64 `json:"backtest_count"`
		} `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &envelope); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if got := envelope.Data; got.FollowerCount != 5 || got.FollowingCount != 6 || got.StrategyCount != 3 || got.BacktestCount != 4 {
		t.Fatalf("unexpected profile counts: %+v", got)
	}
}
