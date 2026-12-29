package handler

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/agoXQ/QuantLab/app/gateway/internal/svc"
	"github.com/agoXQ/QuantLab/app/market/pb"
	"github.com/agoXQ/QuantLab/pkg/response"
	"github.com/gin-gonic/gin"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/structpb"
)

// Record the generated client's unary call without starting a Market server.
type fundRankingConn struct {
	grpc.ClientConnInterface
	method  string
	request proto.Message
	err     error
}

func (c *fundRankingConn) Invoke(_ context.Context, method string, args, reply any, _ ...grpc.CallOption) error {
	c.method, c.request = method, args.(proto.Message)
	if c.err != nil {
		return c.err
	}
	return reply.(*structpb.Struct).UnmarshalJSON([]byte(`{"total":23,"items":[{"code":"BK0013"}]}`))
}

func fundRankingRouter(conn *fundRankingConn) *gin.Engine {
	r := gin.New()
	client := pb.NewMarketDashboardServiceClient(conn)
	NewHandler(&svc.ServiceContext{MarketDashboard: client}).registerMarketDashboards(r.Group("/api/v1/markets"))
	return r
}

const fundRankingPath = "/api/v1/markets/funds/rankings?date=2026-12-28&category=concept&direction=inflow"

func TestFundRankingsInvalidPage(t *testing.T) {
	conn := &fundRankingConn{}
	r := fundRankingRouter(conn)
	for _, page := range []string{"0", "", "-1", "1.5", "2147483648"} {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, fundRankingPath+"&page="+page, nil))
		var got response.Response
		if w.Code != http.StatusBadRequest || json.Unmarshal(w.Body.Bytes(), &got) != nil || got.Code != 10001 || got.Message != "invalid ranking page" {
			t.Errorf("page=%q: want HTTP 400 code 10001, got %d %s", page, w.Code, w.Body)
		}
	}
	if conn.request != nil {
		t.Fatalf("invalid page reached Market: %v", conn.request)
	}
}

func TestFundRankingsRouting(t *testing.T) {
	conn := &fundRankingConn{}
	r := fundRankingRouter(conn)
	for _, tc := range []struct {
		category, direction, query string
		page                       int32
	}{
		{"industry", "inflow", "", 1},
		{"industry", "outflow", "&page=1", 1},
		{"concept", "inflow", "&page=2", 2},
		{"concept", "outflow", "&page=2", 2},
		{"region", "inflow", "&page=3", 3},
		{"region", "outflow", "&page=3", 3},
		{"stock", "inflow", "&page=1001", 1001},
		{"stock", "outflow", "&page=2147483647", 2147483647},
	} {
		path := "/api/v1/markets/funds/rankings?date=2026-12-28&category=" + tc.category + "&direction=" + tc.direction + tc.query
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
		want := &pb.DashboardFundRankingsRequest{Date: "2026-12-28", Category: tc.category, Direction: tc.direction, Page: tc.page}
		if conn.method != pb.MarketDashboardService_FundRankings_FullMethodName || !proto.Equal(conn.request, want) {
			t.Errorf("%s: got RPC %s %v, want FundRankings %v", path, conn.method, conn.request, want)
		}
		var got struct {
			Code    int
			Message string
			Data    struct {
				Total int
				Items []struct{ Code string }
			}
		}
		if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &got) != nil || got.Code != 0 || got.Message != "success" ||
			got.Data.Total != 23 || len(got.Data.Items) != 1 || got.Data.Items[0].Code != "BK0013" {
			t.Errorf("%s: unexpected envelope %d %s", path, w.Code, w.Body)
		}
	}
}

func TestFundRankingsErrors(t *testing.T) {
	conn := &fundRankingConn{}
	r := fundRankingRouter(conn)
	for _, tc := range []struct {
		rpc              codes.Code
		httpStatus, code int
	}{
		{codes.InvalidArgument, http.StatusBadRequest, 10001},
		{codes.Unavailable, http.StatusServiceUnavailable, 50006},
		{codes.DeadlineExceeded, http.StatusGatewayTimeout, 50005},
	} {
		conn.err = status.Error(tc.rpc, "ranking error")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, fundRankingPath+"&page=2", nil))
		var got response.Response
		if w.Code != tc.httpStatus || json.Unmarshal(w.Body.Bytes(), &got) != nil || got.Code != tc.code || got.Data != nil {
			t.Errorf("%s: got %d %s", tc.rpc, w.Code, w.Body)
		}
	}
}

func TestFundRankingsExistingRoutes(t *testing.T) {
	conn := &fundRankingConn{}
	r := fundRankingRouter(conn)
	for _, tc := range []struct {
		path, method string
		request      proto.Message
	}{
		{"/funds", pb.MarketDashboardService_Funds_FullMethodName, &pb.DashboardDateRequest{}},
		{"/funds?date=2026-12-28", pb.MarketDashboardService_Funds_FullMethodName, &pb.DashboardDateRequest{Date: "2026-12-28"}},
		{"/turnover?page=2", pb.MarketDashboardService_Turnover_FullMethodName, &pb.DashboardTurnoverRequest{Page: 2}},
		{"/quotes/600000.SH/chart-context?groups=flow", pb.MarketDashboardService_ChartContext_FullMethodName, &pb.ChartContextRequest{Code: "600000.SH", Groups: "flow"}},
	} {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/markets"+tc.path, nil))
		if w.Code != http.StatusOK || conn.method != tc.method || !proto.Equal(conn.request, tc.request) {
			t.Errorf("%s: got HTTP %d, RPC %s %v", tc.path, w.Code, conn.method, conn.request)
		}
	}
}
