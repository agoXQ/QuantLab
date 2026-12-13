package evaluator

import (
	"context"
	"time"
)

// DailySnapshotSource takes a read-only publication frontier for supplemental
// market data. It is independent of the canonical OHLCV data version.
type DailySnapshotSource interface {
	LatestDailySnapshot(context.Context) (string, error)
}

type dailySnapshotKey struct{}

func WithDailySnapshot(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, dailySnapshotKey{}, id)
}

func DailySnapshot(ctx context.Context) string {
	id, _ := ctx.Value(dailySnapshotKey{}).(string)
	return id
}

type dailyCutoffKey struct{}

// WithDailyCutoff preserves explicitly timed requests, including midnight.
func WithDailyCutoff(ctx context.Context, cutoff time.Time) context.Context {
	return context.WithValue(ctx, dailyCutoffKey{}, cutoff)
}

func DailyCutoff(ctx context.Context) (time.Time, bool) {
	cutoff, ok := ctx.Value(dailyCutoffKey{}).(time.Time)
	return cutoff, ok
}

// SecurityNameKey identifies a historical lookup on the formula's day axis.
// Code may carry a market suffix. A bare code must resolve unambiguously.
type SecurityNameKey struct {
	Code string
	Day  time.Time
}

type SecurityNamesPort interface {
	LoadSecurityNames(ctx context.Context, asOf time.Time, keys []SecurityNameKey) (map[SecurityNameKey]string, error)
}
