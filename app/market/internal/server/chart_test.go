package server

import (
	"github.com/agoXQ/QuantLab/app/market/pb"
	"testing"
)

func TestChartContract(t *testing.T) {
	if pb.File_api_market_v1_dashboard_proto.Services().ByName("MarketDashboardService").Methods().ByName("ChartContext") == nil {
		t.Error("missing versioned chart query")
	}
}
