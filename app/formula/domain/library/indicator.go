package library

import (
	"context"
	"errors"
	"time"
)

var ErrAmbiguousIndicator = errors.New("指标名称存在多个可访问的版本")

// IndicatorSource resolves a name against a fixed revision cutoff and current
// access. A missing or inaccessible formula returns nil.
type IndicatorSource interface {
	FindIndicator(ctx context.Context, ownerID int64, name string, at time.Time) (*SavedFormula, error)
}

type IndicatorVersions interface {
	LatestIndicatorRevision(context.Context) (string, error)
}

type indicatorFrontierKey struct{}

func WithIndicatorFrontier(ctx context.Context, revision int64) context.Context {
	return context.WithValue(ctx, indicatorFrontierKey{}, revision)
}

func IndicatorFrontier(ctx context.Context) (int64, bool) {
	value, ok := ctx.Value(indicatorFrontierKey{}).(int64)
	return value, ok
}
