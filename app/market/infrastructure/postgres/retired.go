package postgres

import (
	"context"
	"fmt"
	"github.com/agoXQ/QuantLab/pkg/replaydata"
)

type retiredKey struct{}

func retiredScope(ctx context.Context) string { v, _ := ctx.Value(retiredKey{}).(string); return v }
func FrozenRetired(ctx context.Context, sha string) (context.Context, error) {
	if sha == "" {
		return ctx, nil
	}
	if timeline(ctx) == nil {
		return ctx, fmt.Errorf("missing timeline")
	}
	if _, err := replaydata.Retired(sha); err != nil {
		return ctx, err
	}
	return context.WithValue(ctx, retiredKey{}, sha), nil
}
func retiredCell(q replaydata.RetiredQuote, r *replaydata.Retirement) string {
	r.Supplemental++
	flags := "00"
	if q.Status != "trade" {
		flags = "10"
		if q.Status == "dual" {
			r.Dual++
		} else {
			r.Single++
		}
	}
	return fmt.Sprintf("|%s%.4f,%.4f,%.4f,%.4f,%d,%.4f,)", flags, q.Open, q.High, q.Low, q.Close, q.Volume, q.Amount)
}
