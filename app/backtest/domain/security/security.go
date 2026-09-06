// Package security defines the narrow stock-universe read model used by Backtest.
package security

import "context"

// Query scopes a stock universe lookup.
type Query struct {
	Market    string
	Exchange  string
	AssetType string
	Status    string
	Cursor    string
	Limit     int
}

// Source provides tradable stock codes without coupling Backtest to Market Data internals.
type Source interface {
	ListCodes(ctx context.Context, query Query) ([]string, string, error)
}

// StaticSource is the fallback source for in-memory smoke tests.
type StaticSource struct {
	Codes []string
}

// ListCodes implements Source.
func (s StaticSource) ListCodes(_ context.Context, _ Query) ([]string, string, error) {
	out := make([]string, 0, len(s.Codes))
	seen := make(map[string]struct{}, len(s.Codes))
	for _, code := range s.Codes {
		if code == "" {
			continue
		}
		if _, ok := seen[code]; ok {
			continue
		}
		seen[code] = struct{}{}
		out = append(out, code)
	}
	return out, "", nil
}
