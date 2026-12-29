// Package adjustment implements the price adjustment domain service.
//
// We use the upstream-provided AdjFactor on each MarketBar (Tushare/AkShare
// publishes it) and apply forward-adjustment (前复权) by default, which is the
// MVP requirement called out in the PRD and TD documents.
package adjustment

import (
	"context"
	"fmt"
	"math"

	domainAdj "github.com/agoXQ/QuantLab/app/market/domain/adjustment"
	domainErr "github.com/agoXQ/QuantLab/app/market/domain/errors"
	"github.com/agoXQ/QuantLab/app/market/domain/marketbar"
	"github.com/agoXQ/QuantLab/app/market/domain/valueobject"
)

// FactorAdjuster computes adjusted prices using the AdjFactor stored on each
// raw bar.
//
// Pre-adjustment formula:
//
//	adjusted_price = raw_price * adj_factor / latest_adj_factor
//
// Post-adjustment formula:
//
//	adjusted_price = raw_price * adj_factor
type FactorAdjuster struct{}

// NewFactorAdjuster returns the default Adjuster implementation.
func NewFactorAdjuster() domainAdj.Adjuster {
	return &FactorAdjuster{}
}

// Apply implements domainAdj.Adjuster.
func (a *FactorAdjuster) Apply(ctx context.Context, bars []*marketbar.MarketBar, mode valueobject.Adjustment) ([]*marketbar.MarketBar, error) {
	if len(bars) == 0 || mode == valueobject.AdjustmentNone {
		return bars, nil
	}

	if bars[len(bars)-1] == nil {
		return nil, domainErr.ErrInvalidAdjustment
	}
	return ApplyWithAnchor(bars, mode, bars[len(bars)-1].AdjFactor)
}

// ApplyWithAnchor keeps earlier pages on the effective date's price scale.
func ApplyWithAnchor(bars []*marketbar.MarketBar, mode valueobject.Adjustment, anchor float64) ([]*marketbar.MarketBar, error) {
	if mode == valueobject.AdjustmentNone {
		return bars, nil
	}
	if !mode.IsValid() || (mode == valueobject.AdjustmentPre && !validFactor(anchor)) {
		return nil, domainErr.ErrInvalidAdjustment
	}
	out := make([]*marketbar.MarketBar, len(bars))
	for i, b := range bars {
		if b == nil || !validFactor(b.AdjFactor) {
			return nil, fmt.Errorf("%w: missing adjustment factors; request unadjusted prices", domainErr.ErrInvalidAdjustment)
		}
		factor := b.AdjFactor
		if mode == valueobject.AdjustmentPre {
			factor /= anchor
		}
		adjusted := *b
		adjusted.Open *= factor
		adjusted.High *= factor
		adjusted.Low *= factor
		adjusted.Close *= factor
		out[i] = &adjusted
	}
	return out, nil
}

func validFactor(n float64) bool { return n > 0 && !math.IsInf(n, 0) }
