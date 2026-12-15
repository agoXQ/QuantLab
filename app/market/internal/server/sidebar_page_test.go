package server

import (
	"context"
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/encoding/protojson"

	"github.com/agoXQ/QuantLab/app/market/application/market"
	"github.com/agoXQ/QuantLab/app/market/domain/security"
	"github.com/agoXQ/QuantLab/app/market/internal/svc"
	"github.com/agoXQ/QuantLab/app/market/pb"
)

type sidebarRepo struct{ security.Repository }

func (sidebarRepo) ListPage(ctx context.Context, q security.ListQuery, p, s int32) ([]*security.Security, int32, error) {
	if p != 317 || s != 9 || q.Keyword != "abc" {
		panic("wrong page or filter")
	}
	return nil, 5266, ctx.Err()
}

func TestSidebarPageRPC(t *testing.T) {
	sc := &svc.ServiceContext{MarketService: market.NewService(market.Dependencies{Securities: sidebarRepo{}})}
	l := NewMarketDataServiceServer(sc)
	var req pb.ListSecuritiesRequest
	if err := protojson.Unmarshal([]byte(`{"keyword":" abc ","pagination":{"page":317,"pageSize":9}}`), &req); err != nil {
		t.Fatal(err)
	}
	out, err := l.ListSecurities(t.Context(), &req)
	if err != nil {
		t.Fatal(err)
	}
	if p := out.GetPagination(); p.GetTotal() != 5266 || p.Page != 317 || p.PageSize != 9 || out.Cursor != nil {
		t.Fatal(out)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := sc.MarketService.ListSecurities(ctx, market.ListSecuritiesQuery{Keyword: "abc", Pagination: &market.SecurityPage{Page: 317, Size: 9}}); err != context.Canceled {
		t.Fatal(err)
	}
	for _, raw := range []string{`{"pagination":{}}`, `{"pagination":{"page":1,"pageSize":501}}`, `{"pagination":{"page":317,"pageSize":9},"cursor":{}}`, `{"pagination":{"page":317,"pageSize":9},"limit":9}`} {
		if err := protojson.Unmarshal([]byte(raw), &req); err != nil {
			t.Fatal(err)
		}
		if _, err := l.ListSecurities(t.Context(), &req); status.Code(err) != codes.InvalidArgument {
			t.Fatal(raw, err)
		}
	}
}
