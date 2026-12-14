package handler

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/agoXQ/QuantLab/app/backtest/pb"
	"github.com/agoXQ/QuantLab/app/gateway/internal/svc"
	"github.com/gin-gonic/gin"
	"google.golang.org/grpc"
)

type captureDecision struct {
	pb.BacktestServiceClient
	req *pb.CreateBacktestRequest
}

func (m *captureDecision) CreateBacktest(_ context.Context, r *pb.CreateBacktestRequest, _ ...grpc.CallOption) (*pb.CreateBacktestResponse, error) {
	m.req = r
	return &pb.CreateBacktestResponse{JobId: 1}, nil
}

func TestDecisionGateway(t *testing.T) {
	m := new(captureDecision)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Set("gateway_caller_id", int64(3))
	c.Request = httptest.NewRequest("POST", "/", strings.NewReader(`{"strategy_id":2,"start_date":"2024-01-02","end_date":"2024-02-02","decision_policy":{"version":1,"max_positions":5}}`))
	NewHandler(&svc.ServiceContext{Backtest: m}).backtestCreate(c)
	raw, _ := json.Marshal(m.req)
	if !strings.Contains(string(raw), `"max_positions":5`) {
		t.Fatalf("policy lost %s", raw)
	}
}
