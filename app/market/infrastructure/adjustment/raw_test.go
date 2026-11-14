package adjustment

import (
	"context"
	"github.com/agoXQ/QuantLab/app/market/domain/marketbar"
	"github.com/agoXQ/QuantLab/app/market/domain/valueobject"
	"testing"
)

func TestRawBarsCannotBeAdjusted(t *testing.T) {
	bars := []*marketbar.MarketBar{{Close: 10, AdjFactor: 0}}
	a := NewFactorAdjuster()
	for _, mode := range []valueobject.Adjustment{valueobject.AdjustmentPre, valueobject.AdjustmentPost} {
		if _, err := a.Apply(context.Background(), bars, mode); err == nil {
			t.Fatal("missing factors silently accepted")
		}
	}
	out, err := a.Apply(context.Background(), bars, valueobject.AdjustmentNone)
	if err != nil || out[0].Close != 10 {
		t.Fatal(out, err)
	}
}
