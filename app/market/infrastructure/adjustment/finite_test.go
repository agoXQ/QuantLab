package adjustment

import (
	"github.com/agoXQ/QuantLab/app/market/domain/marketbar"
	"github.com/agoXQ/QuantLab/app/market/domain/valueobject"
	"math"
	"testing"
)

func TestRejectNonFinite(t *testing.T) {
	for _, n := range []float64{math.NaN(), math.Inf(1)} {
		for _, mode := range []valueobject.Adjustment{valueobject.AdjustmentPre, valueobject.AdjustmentPost} {
			if _, e := NewFactorAdjuster().Apply(t.Context(), []*marketbar.MarketBar{{AdjFactor: n, Close: 5}}, mode); e == nil {
				t.Error("invalid factor accepted", n)
			}
		}
	}
}
