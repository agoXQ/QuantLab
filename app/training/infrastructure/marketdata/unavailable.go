package marketdata

import (
	"context"
	"fmt"

	domainErr "github.com/agoXQ/QuantLab/app/training/domain/errors"
	dom "github.com/agoXQ/QuantLab/app/training/domain/training"
)

// UnavailableProvider fails fast when the configured real market data source is unavailable.
// It prevents production-like configurations from silently falling back to synthetic samples.
type UnavailableProvider struct {
	cause error
}

func NewUnavailableProvider(cause error) *UnavailableProvider {
	return &UnavailableProvider{cause: cause}
}

func (p *UnavailableProvider) Generate(ctx context.Context, req dom.CreateTrainingInput) (*dom.OpportunityBatch, []*dom.Opportunity, error) {
	_ = ctx
	_ = req
	return nil, nil, p.err()
}

func (p *UnavailableProvider) LoadReplayBars(ctx context.Context, opportunity *dom.Opportunity, adjustment string) ([]dom.Bar, error) {
	_ = ctx
	_ = opportunity
	_ = adjustment
	return nil, p.err()
}

func (p *UnavailableProvider) err() error {
	if p == nil || p.cause == nil {
		return domainErr.ErrMarketDataUnavailable
	}
	return fmt.Errorf("%w: %v", domainErr.ErrMarketDataUnavailable, p.cause)
}
