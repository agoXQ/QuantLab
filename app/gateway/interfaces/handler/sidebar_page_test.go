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
