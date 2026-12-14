package handler

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/agoXQ/QuantLab/app/gateway/internal/svc"
	"github.com/agoXQ/QuantLab/app/market/pb"
	"github.com/gin-gonic/gin"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestPatternEndpoints(t *testing.T) {
	r := gin.New()
	NewHandler(&svc.ServiceContext{}).registerMarkets(r.Group("/api/v1"))
	for _, v := range []struct{ method, path string }{{"GET", "pattern-bars"}, {"POST", "pattern-screen"}} {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(v.method, "/api/v1/markets/"+v.path, strings.NewReader("{}")))
		if w.Code != 503 {
			t.Fatal(w.Code)
		}
	}
}

type testPatternClient struct {
	pb.PatternServiceClient
}

func (testPatternClient) Screen(ctx context.Context, q *pb.PatternQuery, opts ...grpc.CallOption) (*pb.PatternResult, error) {
	if q.Universe == "timeout" {
		return nil, status.Error(codes.DeadlineExceeded, "timeout")
	}
	return &pb.PatternResult{Json: []byte(`{"hits":0}`)}, nil
}
func TestPatternWatchlistInput(t *testing.T) {
	r := gin.New()
	NewHandler(&svc.ServiceContext{Pattern: testPatternClient{}}).registerMarkets(r.Group("/api/v1"))
	for _, tc := range []struct {
		payload, auth string
		want          int
	}{
		{`{"universe":"watchlist","owner_id":5}`, "", 400},
		{`{"universe":"watchlist"}`, "Bearer invalid", 401},
		{`{"universe":"watchlist","guest_codes":["600000"]}`, "", 200},
		{`{"universe":"timeout"}`, "", 504},
	} {
		w := httptest.NewRecorder()
		req := httptest.NewRequest("POST", "/api/v1/markets/pattern-screen", strings.NewReader(tc.payload))
		req.Header.Set("Authorization", tc.auth)
		r.ServeHTTP(w, req)
		if w.Code != tc.want {
			t.Errorf("got %d want %d", w.Code, tc.want)
		}
	}
}
