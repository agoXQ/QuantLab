// Package dailysync implements bounded-memory, resumable A-share daily ingestion.
package dailysync

import (
	"context"
	"fmt"
	"sort"
	"time"

	"github.com/agoXQ/QuantLab/app/market/domain/calendar"
	"github.com/agoXQ/QuantLab/app/market/domain/marketbar"
	"github.com/agoXQ/QuantLab/app/market/domain/security"
	"github.com/agoXQ/QuantLab/app/market/domain/valueobject"
)

// Version is a mutable operational dataset, not an immutable backtest snapshot.
const Version = "tushare-daily-v1"

type Source interface {
	FetchSecurities(context.Context, valueobject.Market) ([]*security.Security, error)
	FetchCalendar(context.Context, valueobject.Market, valueobject.DateRange) ([]calendar.TradingDay, error)
	FetchDailyMarket(context.Context, time.Time) ([]*marketbar.MarketBar, error)
}
type Store interface {
	Completed(context.Context, time.Time) (bool, error)
	SaveDay(context.Context, time.Time, []*marketbar.MarketBar) error
	SaveMaster(context.Context, []*security.Security, []calendar.TradingDay) error
}
type Options struct {
	Start, End time.Time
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
	secs, err := retry(ctx, o, func() ([]*security.Security, error) { return source.FetchSecurities(ctx, valueobject.MarketCN) })
	if err != nil {
		return err
	}
	if len(secs) == 0 {
		return fmt.Errorf("empty security master")
	}
	// Calendar requests are bounded to one year and must cover every date.
	var days []calendar.TradingDay
	for start := o.Start; !start.After(o.End); {
		end := start.AddDate(1, 0, 0).AddDate(0, 0, -1)
		if end.After(o.End) {
			end = o.End
		}
		batch, err := retry(ctx, o, func() ([]calendar.TradingDay, error) {
			return source.FetchCalendar(ctx, valueobject.MarketCN, valueobject.DateRange{Start: start, End: end})
		})
		if err != nil {
			return err
		}
		byDate := map[string]calendar.TradingDay{}
		for _, d := range batch {
			key := d.TradeDate.Format("2006-01-02")
			if _, ok := byDate[key]; ok {
				return fmt.Errorf("duplicate calendar date %s", key)
			}
			byDate[key] = d
		}
		for d := start; !d.After(end); d = d.AddDate(0, 0, 1) {
			day, ok := byDate[d.Format("2006-01-02")]
			if !ok {
				return fmt.Errorf("missing calendar date %s", d.Format("2006-01-02"))
			}
			days = append(days, day)
		}
		start = end.AddDate(0, 0, 1)
	}
	if err = store.SaveMaster(ctx, secs, days); err != nil {
		return err
	}
	sort.Slice(days, func(i, j int) bool { return days[i].TradeDate.Before(days[j].TradeDate) })
	refreshStart := o.End.AddDate(0, 0, 1-o.RefreshDays)
	for _, day := range days {
		if !day.IsOpen {
			continue
		}
		done, err := store.Completed(ctx, day.TradeDate)
		if err != nil {
			return err
		}
		if done && (o.RefreshDays == 0 || day.TradeDate.Before(refreshStart)) {
			continue
		}
		bars, err := retry(ctx, o, func() ([]*marketbar.MarketBar, error) { return source.FetchDailyMarket(ctx, day.TradeDate) })
		if err != nil {
			return fmt.Errorf("sync %s: %w", day.TradeDate.Format("2006-01-02"), err)
		}
		if len(bars) == 0 {
			return fmt.Errorf("empty bars for open date %s", day.TradeDate)
		}
		for _, bar := range bars {
			if bar == nil || !bar.TradeDate.Equal(day.TradeDate) {
				return fmt.Errorf("invalid bar date")
			}
			bar.DataVersion = Version
		}
		if err = store.SaveDay(ctx, day.TradeDate, bars); err != nil {
			return err
		}
		if o.Logf != nil {
			o.Logf("synced date=%s bars=%d", day.TradeDate.Format("2006-01-02"), len(bars))
		}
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
