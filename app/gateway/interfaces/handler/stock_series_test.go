package handler

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/agoXQ/QuantLab/app/gateway/internal/svc"
	"github.com/agoXQ/QuantLab/app/market/pb"
	"github.com/gin-gonic/gin"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/structpb"
)

type quoteConn struct {
	grpc.ClientConnInterface
	method string
	args   any
	result map[string]any
	err    error
}

func (q *quoteConn) Invoke(ctx context.Context, method string, args, reply any, opts ...grpc.CallOption) error {
	q.method, q.args = method, args
	if q.err != nil {
		return q.err
	}
	b, _ := json.Marshal(q.result)
	return reply.(*structpb.Struct).UnmarshalJSON(b)
}

func quoteAPI(q *quoteConn) func(string) *httptest.ResponseRecorder {
	r := gin.New()
	NewHandler(&svc.ServiceContext{MarketDashboard: pb.NewMarketDashboardServiceClient(q)}).registerMarketDashboards(r.Group("/markets"))
	return func(path string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest("GET", "/markets/"+path, nil))
		return w
	}
}

func quoteStatus(code codes.Code, domain, reason string) error {
	s, _ := status.New(code, "行情暂不可用").WithDetails(&errdetails.ErrorInfo{Domain: domain, Reason: reason})
	return s.Err()
}

func TestStockSeriesHTTP(t *testing.T) {
	q := &quoteConn{result: map[string]any{"code": "600693.SH", "version": "42", "items": []any{}, "anchor_date": nil, "next_before": nil}}
	get := quoteAPI(q)
	const url = "quotes/600693/series?period=week&adjustment=pre"
	w := get(url)
	if w.Code != 200 || !strings.HasSuffix(q.method, "/StockSeries") || !strings.Contains(w.Body.String(), `"version":"42"`) {
		t.Fatalf("series status=%d, method=%s, body=%s", w.Code, q.method, w.Body.String())
	}
	for _, tc := range []struct {
		code   codes.Code
		reason string
		http   int
	}{
		{codes.AlreadyExists, "SERIES_CHANGED", 409}, {codes.FailedPrecondition, "SERIES_GAP", 422}, {codes.FailedPrecondition, "FACTOR_UNAVAILABLE", 422},
	} {
		q.err = quoteStatus(tc.code, "market.quantlab", tc.reason)
		if w = get(url); w.Code != tc.http || !strings.Contains(w.Body.String(), `"reason":"`+tc.reason+`"`) {
			t.Fatal(tc, w.Code, w.Body.String())
		}
	}
}
func TestStockSeriesHTTPParams(t *testing.T) {
	q := &quoteConn{result: map[string]any{}}
	get := quoteAPI(q)
	const path = "quotes/600693/series?period=week&adjustment=pre"
	for _, suffix := range []string{"&limit=241", "&limit=0", "&limit=1&limit=2", "&period=month", "&before=", "&extra=test", "&version=%GG"} {
		if w := get(path + suffix); w.Code != 400 || q.method != "" {
			t.Fatal(suffix, w.Code, q.method)
		}
	}
	w := get(path + "&to=2024-04-10&before=2024-04-08&version=42&effective_to=2024-04-10&anchor_date=2024-04-10&limit=1")
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	in := q.args.(*pb.StockSeriesRequest)
	if in.Code != "600693" || in.Period != "week" || in.Adjustment != "pre" || in.To != "2024-04-10" || in.Before != "2024-04-08" || in.Version != "42" || in.AnchorDate != in.To || in.EffectiveTo != in.To || in.GetLimit() != 1 {
		t.Fatal(in)
	}
	q.err = quoteStatus(codes.FailedPrecondition, "foreign", "SERIES_GAP")
	if w = get(path); w.Code != 400 || strings.Contains(w.Body.String(), "SERIES_GAP") {
		t.Fatal(w.Code, w.Body.String())
	}
	q.err = status.Error(codes.Unimplemented, "old service")
	if w = get(path); w.Code != 503 {
		t.Fatal(w.Code, w.Body.String())
	}
	q.err = nil
	if w = get("etfs/510300/history?to=2024-04-10"); w.Code != 200 || !q.args.(*pb.DashboardSymbolRequest).Etf {
		t.Fatal(w.Code, q.args)
	}
	if w = get("quotes/600693/history?chart=true"); w.Code != 200 || !q.args.(*pb.DashboardSymbolRequest).Chart {
		t.Fatal(w.Code, q.args)
	}
	if w = get("quotes/600693/chart-context?version=42"); w.Code != 200 || q.args.(*pb.ChartContextRequest).Version != "42" {
		t.Fatal(w.Code, q.args)
	}
}
