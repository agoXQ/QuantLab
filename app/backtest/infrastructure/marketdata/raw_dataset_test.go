package marketdata

import (
	"context"
	dommarket "github.com/agoXQ/QuantLab/app/backtest/domain/marketdata"
	"github.com/agoXQ/QuantLab/app/market/domain/marketbar"
	marketVO "github.com/agoXQ/QuantLab/app/market/domain/valueobject"
	"testing"
)

func TestBasicDatasetBacktestAdjustmentGuard(t *testing.T) {
	repo := batchBarRepositoryFunc(func(context.Context, marketbar.BatchRangeQuery) (map[string][]*marketbar.MarketBar, error) {
		return map[string][]*marketbar.MarketBar{"600000": {{StockCode: "600000", Close: 10, DataVersion: marketbar.RawDailyVersion}}}, nil
	})
	req := dommarket.BarsRequest{StockCodes: []string{"600000"}}
	if _, err := NewFromMarketServiceWithBars(nil, repo, marketVO.AdjustmentPre).LoadBars(context.Background(), req); err == nil {
		t.Fatal("raw data used as adjusted prices")
	}
	out, err := NewFromMarketServiceWithBars(nil, repo, marketVO.AdjustmentNone).LoadBars(context.Background(), req)
	if err != nil || len(out["600000"]) != 1 || out["600000"][0].Close != 10 {
		t.Fatal(out, err)
	}
}
