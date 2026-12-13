package tests

import (
	"testing"

	backtestpb "github.com/agoXQ/QuantLab/app/backtest/pb"
	strategypb "github.com/agoXQ/QuantLab/app/strategy/pb"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
)

func TestFormulaProfileWireContract(t *testing.T) {
	for _, item := range []proto.Message{
		&strategypb.CreateVersionRequest{}, &strategypb.StrategyVersion{}, &backtestpb.BacktestJob{},
	} {
		if err := protojson.Unmarshal([]byte(`{"formula_profile":"tdx_daily_v1"}`), item); err != nil {
			t.Errorf("%T cannot carry a selected profile: %v", item, err)
		}
	}
}
