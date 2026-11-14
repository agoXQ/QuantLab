package tests

import (
	"context"
	"errors"
	appMarket "github.com/agoXQ/QuantLab/app/market/application/market"
	"github.com/agoXQ/QuantLab/app/market/domain/dataversion"
	domainErr "github.com/agoXQ/QuantLab/app/market/domain/errors"
	"github.com/agoXQ/QuantLab/app/market/domain/marketbar"
	"github.com/agoXQ/QuantLab/app/market/domain/valueobject"
	"testing"
	"time"
)

func TestBasicDatasetDefaultsToRaw(t *testing.T) {
	f := newFixture()
	ctx := context.Background()
	version := marketbar.RawDailyVersion
	if err := f.versions.Create(ctx, &dataversion.DataVersion{Version: version, CreatedAt: time.Now()}); err != nil {
		t.Fatal(err)
	}
	if err := f.bars.BulkUpsert(ctx, []*marketbar.MarketBar{{StockCode: "600000", Period: valueobject.PeriodDay, TradeDate: time.Now(), Close: 10, DataVersion: version}}); err != nil {
		t.Fatal(err)
	}
	q := appMarket.GetBarsQuery{StockCode: "600000", DataVersion: version}
	result, err := f.svc.GetBars(ctx, q)
	if err != nil || result.Adjustment != valueobject.AdjustmentNone || len(result.Items) != 1 || result.Items[0].Close != 10 {
		t.Fatal(result, err)
	}
	q.Adjustment = valueobject.AdjustmentPre
	if _, err = f.svc.GetBars(ctx, q); !errors.Is(err, domainErr.ErrInvalidAdjustment) {
		t.Fatal("explicit adjustment silently accepted", err)
	}
}
