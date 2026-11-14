package handler

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	backtestpb "github.com/agoXQ/QuantLab/app/backtest/pb"
	"github.com/agoXQ/QuantLab/app/gateway/internal/svc"
	userpb "github.com/agoXQ/QuantLab/app/user/pb"
	"github.com/gin-gonic/gin"
	"google.golang.org/grpc"
)

type dashboardBacktestClient struct {
	backtestpb.BacktestServiceClient
	request *backtestpb.GetDashboardMetricsRequest
}

func (f *dashboardBacktestClient) GetDashboardMetrics(_ context.Context, in *backtestpb.GetDashboardMetricsRequest, _ ...grpc.CallOption) (*backtestpb.GetDashboardMetricsResponse, error) {
	f.request = in
	return &backtestpb.GetDashboardMetricsResponse{ActiveStrategies: 12, TodayBacktests: 34}, nil
}

type dashboardUserClient struct{ userpb.UserServiceClient }

func (dashboardUserClient) CountCreators(context.Context, *userpb.CountCreatorsRequest, ...grpc.CallOption) (*userpb.CountCreatorsResponse, error) {
	return &userpb.CountCreatorsResponse{Count: 56}, nil
}

func TestDashboardMetrics(t *testing.T) {
	gin.SetMode(gin.TestMode)
	backtest := &dashboardBacktestClient{}
	h := NewHandler(&svc.ServiceContext{Backtest: backtest, User: dashboardUserClient{}})
	router := gin.New()
	h.registerDashboard(router.Group("/api/v1"))
	w := httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/dashboard/metrics", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
	}
	var body struct {
		Data struct {
			ActiveStrategies int64 `json:"active_strategies"`
			TodayBacktests   int64 `json:"today_backtests"`
			Creators         int64 `json:"community_creators"`
		} `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Data.ActiveStrategies != 12 || body.Data.TodayBacktests != 34 || body.Data.Creators != 56 {
		t.Fatalf("unexpected counts: %+v", body.Data)
	}
	if backtest.request == nil || backtest.request.TodayStartUnix >= backtest.request.TomorrowStartUnix {
		t.Fatalf("invalid time window: %+v", backtest.request)
	}
}

func TestDashboardWindowUsesShanghaiCalendarDay(t *testing.T) {
	now := time.Date(2026, 9, 15, 16, 30, 0, 0, time.UTC)
	active, today, tomorrow := dashboardWindow(now)
	if today.Format("2006-01-02 15:04") != "2026-09-16 00:00" || tomorrow.Sub(today) != 24*time.Hour || now.Sub(active) != 30*24*time.Hour {
		t.Fatalf("active=%v today=%v tomorrow=%v", active, today, tomorrow)
	}
}

func TestDashboardMetricsUnavailableIsNotZero(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewHandler(&svc.ServiceContext{})
	router := gin.New()
	h.registerDashboard(router.Group("/api/v1"))
	w := httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/dashboard/metrics", nil))
	if w.Code != http.StatusServiceUnavailable {
		t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
	}
}
