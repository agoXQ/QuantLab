package adjustment

import (
	"testing"

	"github.com/agoXQ/QuantLab/app/market/domain/marketbar"
	"github.com/agoXQ/QuantLab/app/market/domain/valueobject"
)

func TestFixedAnchor(t *testing.T) {
	historical := []*marketbar.MarketBar{{Open: 9, High: 12, Low: 8, Close: 10, AdjFactor: 1}}
	got, err := ApplyWithAnchor(historical, valueobject.AdjustmentPre, 2)
	if err != nil {
		t.Fatal(err)
	}
	if got[0].Close != 5 || got[0].Open != 4.5 || got[0].High != 6 || got[0].Low != 4 || historical[0].Close != 10 {
		t.Fatalf("historical page must use anchor factor 2 for all OHLC, got %+v", got[0])
	}
}
