// Package dailysync implements bounded-memory, resumable A-share daily ingestion.
package dailysync

import (
	"context"
	"fmt"
	"time"

	"github.com/agoXQ/QuantLab/app/market/domain/marketbar"
)

// Version is a mutable operational dataset, not an immutable backtest snapshot.
const Version = marketbar.RawDailyVersion

type Source interface {
	FetchRawDailyMarket(context.Context, time.Time) ([]*marketbar.MarketBar, error)
}
type Store interface {
	Completed(context.Context, time.Time) (bool, error)
	SaveDay(context.Context, time.Time, []*marketbar.MarketBar) error
}
type Options struct {
	Start, End time.Time
	// Sessions, if supplied, contains the verified open dates in the requested range.
	Sessions map[string]bool
	// RefreshDays re-fetches this many calendar days ending at End.
	RefreshDays int
	Attempts    int
	RetryDelay  time.Duration
	Logf        func(string, ...any)
}

// Run scans all requested dates against per-date checkpoints, so holes cannot
// be hidden by a later successful date. Callers must hold an exclusive lock.
func Run(ctx context.Context, source Source, store Store, o Options) error {
	if o.Start.IsZero() || o.End.IsZero() || o.Start.After(o.End) || o.RefreshDays < 0 || o.Attempts < 1 || o.RetryDelay < 0 {
		return fmt.Errorf("invalid sync options")
	}
	refreshStart := o.End.AddDate(0, 0, 1-o.RefreshDays)
	pending := 0
	for date := o.Start; !date.After(o.End); date = date.AddDate(0, 0, 1) {
		if err := ctx.Err(); err != nil {
			return err
		}
		key := date.Format(time.DateOnly)
		if o.Sessions != nil && !o.Sessions[key] {
			continue
		}
		done, err := store.Completed(ctx, date)
		if err != nil {
			return err
		}
		if done && (o.RefreshDays == 0 || date.Before(refreshStart)) {
			continue
		}
		bars, err := retry(ctx, o, func() ([]*marketbar.MarketBar, error) { return source.FetchRawDailyMarket(ctx, date) })
		if err != nil {
			return fmt.Errorf("sync %s: %w", date.Format("2006-01-02"), err)
		}
		if len(bars) == 0 {
			// On a verified open session, keep the checkpoint pending so a delayed
			// publication can be retried. A missing recent batch should fail the run.
			if o.Sessions != nil && !date.Before(refreshStart) {
				pending++
			}
			if o.Logf != nil {
				o.Logf("no data date=%s; left pending", key)
			}
			continue
		}
		for _, bar := range bars {
			if bar == nil || !bar.TradeDate.Equal(date) || bar.AdjFactor != 0 {
				return fmt.Errorf("invalid bar date")
			}
			bar.DataVersion = Version
		}
		if err = store.SaveDay(ctx, date, bars); err != nil {
			return err
		}
		if o.Logf != nil {
			o.Logf("synced date=%s bars=%d", date.Format("2006-01-02"), len(bars))
		}
	}
	if pending > 0 {
		return fmt.Errorf("%d recent open sessions still pending", pending)
	}
	return nil
}

func retry[T any](ctx context.Context, o Options, fn func() (T, error)) (T, error) {
	var result T
	var err error
	for i := 0; i < o.Attempts; i++ {
		if ctx.Err() != nil {
			return result, ctx.Err()
		}
		result, err = fn()
		if err == nil {
			return result, nil
		}
		if i+1 < o.Attempts {
			timer := time.NewTimer(o.RetryDelay * time.Duration(i+1))
			select {
			case <-ctx.Done():
				timer.Stop()
				return result, ctx.Err()
			case <-timer.C:
			}
		}
	}
	return result, err
}
