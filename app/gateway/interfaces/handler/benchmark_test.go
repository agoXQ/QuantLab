package handler

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/agoXQ/QuantLab/app/backtest/pb"
	"github.com/agoXQ/QuantLab/app/gateway/internal/svc"
	"github.com/gin-gonic/gin"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestTrendRouteAuth(t *testing.T) {
	r := gin.New()
	var uid int64
	r.Use(func(c *gin.Context) { c.Set("gateway_caller_id", uid) })
	NewHandler(&svc.ServiceContext{Backtest: &deletionClient{}}).registerBacktests(r.Group("/api/v1"))
	for _, tc := range []struct {
		user int64
		id   string
		code int
	}{{0, "7", 401}, {7, "0", 400}, {7, "9007199254740992", 400}, {8, "7", 403}} {
		uid = tc.user
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest("GET", "/api/v1/backtests/"+tc.id+"/benchmark", nil))
		if w.Code != tc.code {
			t.Errorf("uid=%d id=%s want %d got %d", uid, tc.id, tc.code, w.Code)
		}
	}
}

type benchmarkClient struct {
	deletionClient
	err    error
	result *pb.GetBenchmarkResponse
}

func (c *benchmarkClient) GetBacktest(ctx context.Context, in *pb.GetBacktestRequest, opts ...grpc.CallOption) (*pb.GetBacktestResponse, error) {
	if in.JobId == 99 {
		return &pb.GetBacktestResponse{}, nil
	}
	return &pb.GetBacktestResponse{Job: &pb.BacktestJob{Id: in.JobId, UserId: 7, StrategyId: 7, VersionId: 24}}, nil
}
func (c *benchmarkClient) GetBenchmark(context.Context, *pb.GetBenchmarkRequest, ...grpc.CallOption) (*pb.GetBenchmarkResponse, error) {
	return c.result, c.err
}

func TestTrendGatewayContract(t *testing.T) {
	r := gin.New()
	r.Use(func(c *gin.Context) { c.Set("gateway_caller_id", int64(7)) })
	client := &benchmarkClient{result: &pb.GetBenchmarkResponse{JobId: 269, StrategyId: 7, VersionId: 24, Code: "000300.SH", InitialCapital: 1000000, Status: "ok", Points: []*pb.BenchmarkPoint{{TradeDate: "2020-01-01", Close: 4000}, {TradeDate: "2020-01-02", Close: 4400}}}}
	NewHandler(&svc.ServiceContext{Backtest: client}).registerBacktests(r.Group("/api/v1"))
	get := func(id string, want int) []byte {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest("GET", "/api/v1/backtests/"+id+"/benchmark?user_id=999", nil))
		if w.Code != want || w.Header().Get("Cache-Control") != "private, no-store" {
			t.Fatalf("%d expected %d: %s", w.Code, want, w.Body)
		}
		return w.Body.Bytes()
	}
	get("99", 404)
	type envelope struct {
		Data map[string]any
		Code int
	}
	var data envelope
	body := get("269", 200)
	if err := json.Unmarshal(body, &data); err != nil || data.Data["job_id"] != float64(269) || len(data.Data["points"].([]any)) != 2 {
		t.Fatalf("bad contract %s", body)
	}
	if path := os.Getenv("TREND_CONTRACT_OUT"); path != "" {
		if err := os.WriteFile(path, body, 0600); err != nil {
			t.Fatal(err)
		}
	}
	client.result.Status = "invalid_capital"
	client.result.InitialCapital = 0
	if err := json.Unmarshal(get("269", 200), &data); err != nil || data.Data["initial_capital"] != nil || len(data.Data["points"].([]any)) != 0 {
		t.Fatal(data)
	}
	client.result.VersionId = 1
	get("269", 403)
	client.err = status.Error(codes.Unimplemented, "old service")
	get("269", 500)
	client.err = status.Error(codes.Unavailable, "指数行情暂不可用")
	if err := json.Unmarshal(get("269", 503), &data); err != nil || data.Code != 50006 {
		t.Fatal(data)
	}
}
