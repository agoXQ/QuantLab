package handler

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/agoXQ/QuantLab/app/gateway/internal/svc"
	"github.com/agoXQ/QuantLab/app/market/pb"
	"github.com/gin-gonic/gin"
	"github.com/zeromicro/go-zero/zrpc"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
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

type optionClient struct {
	pb.PatternServiceClient
	got []grpc.CallOption
}

func (c *optionClient) Preview(ctx context.Context, q *pb.PatternPreview, opts ...grpc.CallOption) (*pb.PatternResult, error) {
	c.got = opts
	return &pb.PatternResult{Json: []byte("{}")}, nil
}
func (c *optionClient) Screen(ctx context.Context, q *pb.PatternQuery, opts ...grpc.CallOption) (*pb.PatternResult, error) {
	c.got = opts
	return &pb.PatternResult{Json: []byte("{}")}, nil
}
func TestPatternCallBudget(t *testing.T) {
	c := new(optionClient)
	r := gin.New()
	NewHandler(&svc.ServiceContext{Pattern: c}).registerMarkets(r.Group("/api/v1"))
	for _, v := range []struct {
		method, path string
		ms           int
	}{{"GET", "bars", 2500}, {"POST", "screen", 5500}} {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(v.method, "/api/v1/markets/pattern-"+v.path, strings.NewReader("{}")))
		if w.Code != 200 || !slices.Contains(c.got, zrpc.WithCallTimeout(time.Duration(v.ms)*time.Millisecond)) {
			t.Errorf("missing %dms timeout", v.ms)
		}
	}
}

func TestPatternHTTPFixture(t *testing.T) {
	if os.Getenv("PATTERN_BROWSER_FIXTURE") != "1" {
		t.Skip("manual browser fixture")
	}
	conn, err := grpc.NewClient("127.0.0.1:56550", grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	r := gin.New()
	NewHandler(&svc.ServiceContext{Pattern: pb.NewPatternServiceClient(conn)}).registerMarkets(r.Group("/api/v1"))
	server := &http.Server{Addr: "127.0.0.1:56551", Handler: r, ReadHeaderTimeout: time.Second}
	time.AfterFunc(12*time.Minute, func() { server.Close() })
	if err = server.ListenAndServe(); err != http.ErrServerClosed {
		t.Fatal(err)
	}
}
