package handler

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"google.golang.org/grpc"

	common "github.com/agoXQ/QuantLab/api/common/v1"
	"github.com/agoXQ/QuantLab/app/gateway/internal/svc"
	"github.com/agoXQ/QuantLab/app/market/pb"
)

type sidebarClient struct {
	pb.MarketDataServiceClient
	calls int
}

func (m *sidebarClient) ListSecurities(ctx context.Context, in *pb.ListSecuritiesRequest, opts ...grpc.CallOption) (*pb.ListSecuritiesResponse, error) {
	m.calls++
	if in.Pagination == nil {
		return &pb.ListSecuritiesResponse{Cursor: &common.Cursor{HasMore: true, NextCursor: "old"}}, nil
	}
	if in.Keyword == "abc" && in.Pagination.Page == 317 && in.Pagination.PageSize == 9 && in.Cursor == nil && in.Limit == 0 {
		return &pb.ListSecuritiesResponse{Pagination: &common.PageResponse{Page: 317, PageSize: 9, Total: 20}}, nil
	}
	return &pb.ListSecuritiesResponse{}, nil
}

func TestSidebarPageGateway(t *testing.T) {
	m := &sidebarClient{}
	h := Handler{svc: &svc.ServiceContext{Market: m}}
	get := func(q string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest("GET", "/?"+q, nil)
		h.marketListSecurities(c)
		return w
	}
	for _, q := range []string{"page=1", "page_size=9", "page=1&page_size=501", "page=0&page_size=9", "page=2147483648&page_size=9", "page=1&page_size=9&limit=", "page=1&page_size=9&cursor=", "page=1&page=2&page_size=9", "page=&page_size=9", "page=1.5&page_size=2"} {
		if w := get(q); w.Code != 400 || m.calls != 0 {
			t.Fatalf("%s returned %d calls %d", q, w.Code, m.calls)
		}
	}
	w := get("page=317&page_size=9&keyword=abc")
	var body struct {
		Data struct {
			Items       []any
			Total, Page int
			Size        int `json:"page_size"`
		}
		Meta *common.Cursor
	}
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil || w.Code != 200 || body.Data.Items == nil || body.Data.Total != 20 || body.Data.Page != 317 || body.Data.Size != 9 || m.calls != 1 {
		t.Fatal(w.Body.String(), err)
	}
	if w = get("page=1&page_size=9"); w.Code != 503 {
		t.Fatal(w.Code)
	}
	w = get("limit=15")
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil || body.Meta.GetNextCursor() != "old" {
		t.Fatal(w.Body.String(), err)
	}
}

func TestSidebarPageGatewayExchange(t *testing.T) {
	testGatewayExchange(t, "page=1&page_size=2", nil)
	m := &locateClient{out: &pb.ListSecuritiesResponse{Cursor: &common.Cursor{HasMore: true, NextCursor: "next"}}}
	h := NewHandler(&svc.ServiceContext{Market: m})
	for _, extra := range []string{"exchange=XX", "exchange=", "exchange=SSE&exchange=BSE", "exchange=SZSE"} {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest("GET", "/?limit=15&"+extra, nil)
		h.marketListSecurities(c)
		var body struct{ Meta *common.Cursor }
		if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil || w.Code != 200 || body.Meta.GetNextCursor() != "next" ||
			m.in == nil || m.in.Exchange != nil || m.in.Limit != 15 || m.in.Cursor == nil {
			t.Fatalf("legacy cursor %s: %s, RPC %v", extra, w.Body.String(), m.in)
		}
	}
}

func testGatewayExchange(t *testing.T, params string, location *pb.SecurityLocation) {
	t.Helper()
	m := &locateClient{out: &pb.ListSecuritiesResponse{
		Pagination: &common.PageResponse{Page: 1, PageSize: 2, Total: 2},
		Securities: []*pb.Security{
			{StockCode: "002493", Exchange: "SZSE"},
			{StockCode: "002654", Exchange: "SZSE"},
		},
		Location:        location,
		AppliedExchange: "SZSE",
	}}
	h := NewHandler(&svc.ServiceContext{Market: m})
	get := func(extra string, wantStatus, wantCode int) {
		t.Helper()
		m.in = nil
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest("GET", "/?"+params+"&keyword=002"+extra, nil)
		h.marketListSecurities(c)
		var body struct {
			Code int
			Data struct {
				Applied *string `json:"applied_exchange"`
				Items   []*pb.Security
			}
		}
		if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil || w.Code != wantStatus || body.Code != wantCode {
			t.Errorf("%s: want %d/%d, got %d %s", extra, wantStatus, wantCode, w.Code, w.Body.String())
		}
		if wantStatus == 400 {
			if m.in != nil {
				t.Errorf("forwarded invalid %s: %v", extra, m.in)
			}
			return
		}
		filtered := extra != ""
		if m.in == nil || m.in.Keyword != "002" || (filtered && m.in.GetExchange() != "SZSE") || (!filtered && m.in.Exchange != nil) {
			t.Errorf("%s: wrong RPC filter %v", extra, m.in)
		}
		if wantStatus == 200 {
			applied := body.Data.Applied
			if body.Data.Items == nil || (applied != nil) != filtered || (filtered && *applied != "SZSE") {
				t.Errorf("%s: wrong data %s", extra, w.Body.String())
			}
		}
	}
	const sz = "&exchange=SZSE"
	get(sz, 200, 0)
	get("", 503, 50006) // unsolicited filter
	m.out.AppliedExchange = ""
	get("", 200, 0)
	get(sz, 503, 50006) // old Market, even if every row happens to match
	m.out.AppliedExchange = "BSE"
	get(sz, 503, 50006)
	m.out.AppliedExchange = "SZSE"
	m.out.Securities[1].Exchange = "SSE" // reject the whole page if only a later row is wrong
	get(sz, 503, 50006)
	m.out.Pagination.Total = 0
	m.out.Securities = nil
	if location != nil {
		m.out.Location = &pb.SecurityLocation{Status: "missing"}
	}
	get(sz, 200, 0)
	m.out.AppliedExchange = ""
	get(sz, 503, 50006)
	for _, value := range []string{"", "szse", "XX", "%20SZSE", "SZSE&exchange=SZSE"} {
		get("&exchange="+value, 400, 10001)
	}
}
