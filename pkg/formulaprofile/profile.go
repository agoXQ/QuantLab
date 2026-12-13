// Package formulaprofile defines the calculation semantics shared by Formula,
// Strategy and Backtest. An omitted value selects the original semantics.
package formulaprofile

import (
	"context"
	"fmt"
)

type Profile string

const (
	QuantLabV1 Profile = "quantlab_v1"
	TDXDailyV1 Profile = "tdx_daily_v1"
)

func Parse(raw string) (Profile, error) {
	switch Profile(raw) {
	case "", QuantLabV1:
		return QuantLabV1, nil
	case TDXDailyV1:
		return TDXDailyV1, nil
	default:
		return "", fmt.Errorf("unsupported formula_profile %q", raw)
	}
}

type contextKey struct{}

func With(ctx context.Context, raw string) (context.Context, error) {
	p, err := Parse(raw)
	if err != nil {
		return ctx, err
	}
	return context.WithValue(ctx, contextKey{}, p), nil
}

func FromContext(ctx context.Context) Profile {
	if p, ok := ctx.Value(contextKey{}).(Profile); ok {
		return p
	}
	return QuantLabV1
}

// HashInput preserves existing formula hashes when the legacy profile applies.
func HashInput(ctx context.Context, expression string) string {
	p := FromContext(ctx)
	if p == QuantLabV1 {
		return expression
	}
	return string(p) + "\x00" + expression
}
