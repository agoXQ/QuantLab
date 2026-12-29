package server

import (
	"context"
	"testing"

	"github.com/agoXQ/QuantLab/app/market/application/market"
	"github.com/agoXQ/QuantLab/app/market/domain/security"
	"github.com/agoXQ/QuantLab/app/market/internal/svc"
	"github.com/agoXQ/QuantLab/app/market/pb"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/encoding/protojson"
)

type locateRepo struct{ security.Repository }

func (locateRepo) Locate(ctx context.Context, q security.ListQuery, l security.Locate) (*security.LocatedPage, error) {
	if q.Keyword != "aB%_" || l.AnchorCode != "0001.SH" || l.Step != 1 || l.Size != 12 {
		panic("invalid location or filter")
	}
	return l.Resolve(12, 24), nil
}

func TestSidebarLocateRPC(t *testing.T) {
	server := NewMarketDataServiceServer(&svc.ServiceContext{MarketService: market.NewService(market.Dependencies{Securities: locateRepo{}})})
	var req pb.ListSecuritiesRequest
	const valid = `"locate":{"anchor_code":" 0001.sh ","step":1,"page_size":12}`
	if err := protojson.Unmarshal([]byte(`{"keyword":" aB%_ ",`+valid+`}`), &req); err != nil {
		t.Fatal(err)
	}
	out, err := server.ListSecurities(t.Context(), &req)
	if err != nil || out.GetLocation().GetStatus() != "found" || out.Location.Position != 13 || out.Location.AnchorPosition != 12 || out.GetPagination().GetPage() != 2 || out.Pagination.PageSize != 12 || out.Pagination.Total != 24 || out.Cursor != nil {
		t.Fatal(out, err)
	}
	for _, raw := range []string{`"locate":{}`, `"locate":{"anchor_code":" ","page_size":1}`, `"locate":{"anchor_code":"X","step":2,"page_size":12}`, `"locate":{"anchor_code":"X","page_size":501}`, valid + `,"cursor":{}`, valid + `,"pagination":{}`, valid + `,"limit":4`} {
		if err := protojson.Unmarshal([]byte("{"+raw+"}"), &req); err != nil {
			t.Fatal(err)
		}
		if _, err := server.ListSecurities(t.Context(), &req); status.Code(err) != codes.InvalidArgument {
			t.Fatal(raw, err)
		}
	}
}

func (exchangeRepo) Locate(ctx context.Context, q security.ListQuery, l security.Locate) (*security.LocatedPage, error) {
	if q.Exchange == "SZSE" {
		return l.Resolve(0, 2), nil
	}
	return l.Resolve(1, 3), nil
}

func TestSidebarLocateRPCExchange(t *testing.T) {
	server := NewMarketDataServiceServer(&svc.ServiceContext{MarketService: market.NewService(market.Dependencies{Securities: exchangeRepo{}})})
	var req pb.ListSecuritiesRequest
	const raw = `{"exchange":"SZSE","locate":{"anchor_code":"600232","step":1,"page_size":1}}`
	if err := protojson.Unmarshal([]byte(raw), &req); err != nil {
		t.Fatal(err)
	}
	out, err := server.ListSecurities(t.Context(), &req)
	if err != nil || out.GetAppliedExchange() != "SZSE" || out.GetLocation().GetStatus() != "missing" || out.GetPagination().GetTotal() != 2 {
		t.Fatalf("SSE anchor outside SZSE should be missing, got %v (%v)", out, err)
	}
}
