package server

import (
	"testing"

	"github.com/agoXQ/QuantLab/app/market/pb"
)

func TestBoardDailyRPC(t *testing.T) {
	for _, name := range []string{"BatchStockPolls", "CastDailyVote"} {
		found := false
		for _, m := range pb.MarketDashboardService_ServiceDesc.Methods {
			if m.MethodName == name {
				found = true
			}
		}
		if !found {
			t.Errorf("missing %s", name)
		}
	}
}
