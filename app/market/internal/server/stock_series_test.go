package server

import (
	"database/sql"
	"testing"

	"github.com/agoXQ/QuantLab/app/market/pb"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestStockSeriesRPCValidation(t *testing.T) {
	s := NewDashboardServer(new(sql.DB))
	zero, large := int32(0), int32(241)
	for _, in := range []*pb.StockSeriesRequest{
		{Code: "600693", Period: "day", Adjustment: "none"},
		{Code: "600693", Period: "week", Adjustment: "pre", To: "0000-01-01"},
		{Code: "bad", Period: "week", Adjustment: "pre"},
		{Code: "600693", Period: "year", Adjustment: "pre"},
		{Code: "600693", Period: "week", Adjustment: "other"},
		{Code: "600693", Period: "week", Adjustment: "post", Limit: &large},
		{Code: "600693", Period: "week", Adjustment: "post", Limit: &zero},
		{Code: "600693", Period: "week", Adjustment: "post", To: "2025-02-29"},
		{Code: "600693", Period: "week", Adjustment: "post", Before: "2024-04-08"},
		{Code: "600693", Period: "week", Adjustment: "post", Version: "42"},
		{Code: "600693", Period: "week", Adjustment: "post", Before: "2024-04-09", AnchorDate: "2024-04-10", EffectiveTo: "2024-04-10", Version: "42"},
	} {
		if _, err := s.StockSeries(t.Context(), in); status.Code(err) != codes.InvalidArgument {
			t.Fatal(in, err)
		}
	}
}
