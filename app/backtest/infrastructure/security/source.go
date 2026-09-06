package security

import (
	"context"
	"strings"

	domsecurity "github.com/agoXQ/QuantLab/app/backtest/domain/security"
	marketSecurity "github.com/agoXQ/QuantLab/app/market/domain/security"
	marketVO "github.com/agoXQ/QuantLab/app/market/domain/valueobject"
)

type marketSecurityLister interface {
	ListSecurities(ctx context.Context, query marketSecurity.ListQuery) ([]*marketSecurity.Security, string, error)
}

// MarketSource adapts the Market Data security repository surface to Backtest's narrow universe source.
type MarketSource struct {
	lister marketSecurityLister
}

// NewMarketSource wires a Backtest security source backed by Market Data repositories.
func NewMarketSource(lister marketSecurityLister) *MarketSource {
	return &MarketSource{lister: lister}
}

// ListCodes implements security.Source.
func (s *MarketSource) ListCodes(ctx context.Context, query domsecurity.Query) ([]string, string, error) {
	if s == nil || s.lister == nil {
		return nil, "", nil
	}
	items, next, err := s.lister.ListSecurities(ctx, marketSecurity.ListQuery{
		Market:    marketVO.Market(strings.ToUpper(strings.TrimSpace(query.Market))),
		Exchange:  strings.ToUpper(strings.TrimSpace(query.Exchange)),
		AssetType: marketVO.AssetType(strings.ToUpper(strings.TrimSpace(query.AssetType))),
		Status:    marketVO.SecurityStatus(strings.ToUpper(strings.TrimSpace(query.Status))),
		Cursor:    query.Cursor,
		Limit:     query.Limit,
	})
	if err != nil {
		return nil, "", err
	}
	codes := make([]string, 0, len(items))
	for _, item := range items {
		if item == nil || item.StockCode == "" {
			continue
		}
		codes = append(codes, item.StockCode)
	}
	return codes, next, nil
}

var _ domsecurity.Source = (*MarketSource)(nil)
