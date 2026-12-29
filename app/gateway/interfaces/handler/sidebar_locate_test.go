package handler

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"slices"
	"testing"

	common "github.com/agoXQ/QuantLab/api/common/v1"
	"github.com/agoXQ/QuantLab/app/gateway/internal/svc"
	"github.com/agoXQ/QuantLab/app/market/pb"
	"github.com/gin-gonic/gin"
	"google.golang.org/grpc"
)

type locateClient struct {
	pb.MarketDataServiceClient
	in  *pb.ListSecuritiesRequest
	out *pb.ListSecuritiesResponse
}

func (m *locateClient) ListSecurities(ctx context.Context, in *pb.ListSecuritiesRequest, _ ...grpc.CallOption) (*pb.ListSecuritiesResponse, error) {
	m.in = in
	return m.out, nil
}

func TestSidebarLocateGateway(t *testing.T) {
	m := &locateClient{}
	h := Handler{svc: &svc.ServiceContext{Market: m}}
	get := func(query string, want int) string {
		t.Helper()
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest("GET", "/?"+query, nil)
		h.marketListSecurities(c)
		if w.Code != want {
			t.Fatalf("%s got %d want %d: %s", query, w.Code, want, w.Body.String())
		}
		return w.Body.String()
	}
	const valid = "anchor_code=600693&step=1&page_size=12"
	for _, q := range []string{"step=0", "anchor_code=600693", "anchor_code=&page_size=1", "anchor_code=x&page_size=0", "anchor_code=x&page_size=501", "anchor_code=x&step=2&page_size=1", "anchor_code=x&step=-2&page_size=1", "anchor_code=x&step=&page_size=1", valid + "&step=1", valid + "&page=1", valid + "&cursor=", valid + "&limit=0", valid + "&anchor_code=x", valid + "&page_size=1", valid + "&keyword=x&keyword=y"} {
		get(q, 400)
		if m.in != nil {
			t.Fatalf("forwarded invalid input %s", q)
		}
	}
	m.out = &pb.ListSecuritiesResponse{Cursor: &common.Cursor{}}
	get(valid, 503)
	m.out = &pb.ListSecuritiesResponse{Pagination: &common.PageResponse{Page: 2, PageSize: 12, Total: 24}}
	get(valid, 503)
	m.out.Location = &pb.SecurityLocation{Status: "found", AnchorPosition: 12, Position: 13}
	get(valid, 503)
	for i := 0; i < 12; i++ {
		m.out.Securities = append(m.out.Securities, &pb.Security{StockCode: fmt.Sprint(600694 + i)})
	}
	var body struct {
		Data struct {
			Items       []*pb.Security
			Page, Total int32
			Size        int32 `json:"page_size"`
			Location    *pb.SecurityLocation
		}
	}
	if err := json.Unmarshal([]byte(get(valid, 200)), &body); err != nil {
		t.Fatal(err)
	}
	d := body.Data
	if d.Page != 2 || d.Size != 12 || d.Total != 24 || len(d.Items) != 12 || d.Items[0].StockCode != "600694" || d.Location.GetStatus() != "found" || d.Location.AnchorPosition != 12 || d.Location.Position != 13 || m.in.Locate.GetStep() != 1 || m.in.Pagination != nil || m.in.Cursor != nil || m.in.Limit != 0 {
		t.Fatal(body, m.in)
	}
	m.out.Location.Position = 14
	get(valid, 503)
	m.out.Location.Position = 13
	m.out.Pagination.Page = 1
	get(valid, 503)
	m.out.Pagination.Page = 2
	m.out.Securities[0].StockCode = "600693"
	get(valid, 503)
	m.out = &pb.ListSecuritiesResponse{Pagination: &common.PageResponse{Page: 1, PageSize: 1}, Location: &pb.SecurityLocation{Status: "missing"}}
	var missing struct {
		Data struct {
			Items    []any
			Location map[string]any
		}
	}
	if err := json.Unmarshal([]byte(get("anchor_code=%2000ab%20&page_size=1&keyword=test", 200)), &missing); err != nil || missing.Data.Items == nil || missing.Data.Location["position"] != float64(0) || missing.Data.Location["anchor_position"] != float64(0) || m.in.Locate.AnchorCode != "00AB" || m.in.Locate.Step != 0 || m.in.Keyword != "test" {
		t.Fatal(missing, m.in, err)
	}
	m.out.Pagination.Total = 1
	m.out.Securities = []*pb.Security{{StockCode: "000001", Industry: "A", Exchange: "SH"}}
	m.out.Location = &pb.SecurityLocation{Status: "boundary", AnchorPosition: 1, Position: 1}
	get("anchor_code=000001&step=-1&page_size=1", 200)
	get("anchor_code=000001&page_size=1", 503)
	for _, path := range []string{"industries", "exchanges"} {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest("GET", "/"+path, nil)
		if path == "industries" {
			h.marketListIndustries(c)
		} else {
			h.marketListExchanges(c)
		}
		var b struct{ Data struct{ Items []string } }
		if err := json.Unmarshal(w.Body.Bytes(), &b); err != nil || m.in.Cursor == nil || m.in.Locate != nil || !slices.Equal(b.Data.Items, []string{map[string]string{"industries": "A", "exchanges": "SH"}[path]}) {
			t.Fatal(m.in, w.Body.String(), err)
		}
	}
}

func TestSidebarLocateGatewayExchange(t *testing.T) {
	testGatewayExchange(t, "anchor_code=002493&page_size=2&step=0", &pb.SecurityLocation{Status: "found", AnchorPosition: 1, Position: 1})
}
