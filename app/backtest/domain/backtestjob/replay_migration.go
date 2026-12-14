package backtestjob

import (
	"context"
	"sort"
	"time"

	"github.com/agoXQ/QuantLab/app/backtest/domain/marketdata"
)

// ReplayMigration identifies both runs while keeping the old result addressable.
type ReplayMigration struct {
	SourceJobID int64  `json:"source_job_id"`
	TargetJobID int64  `json:"target_job_id,omitempty"`
	Status      string `json:"status"`
	Reason      string `json:"reason,omitempty"`
}

// ReplayArchive contains prices and the calendar from the original run.
// Prices are stored already adjusted, exactly as the original provider returned.
type ReplayArchive struct {
	SourceJobID       int64                       `json:"source_job_id"`
	UserID            int64                       `json:"user_id"`
	DataVersion       string                      `json:"data_version"`
	OriginalCreatedAt time.Time                   `json:"original_created_at"`
	Adjustment        string                      `json:"adjustment"`
	Calendar          []time.Time                 `json:"calendar"`
	Bars              map[string][]marketdata.Bar `json:"bars"`
}

func (a ReplayArchive) LoadBars(ctx context.Context, req marketdata.BarsRequest) (map[string][]marketdata.Bar, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	out := make(map[string][]marketdata.Bar, len(req.StockCodes))
	for _, code := range req.StockCodes {
		bars := a.Bars[code]
		first := sort.Search(len(bars), func(i int) bool { return !bars[i].TradeDate.Before(req.Range.Start) })
		last := sort.Search(len(bars), func(i int) bool { return bars[i].TradeDate.After(req.Range.End) })
		out[code] = bars[first:last]
	}
	return out, nil
}

func (a ReplayArchive) TradingDays(ctx context.Context, req marketdata.CalendarRequest) ([]time.Time, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	first := sort.Search(len(a.Calendar), func(i int) bool { return !a.Calendar[i].Before(req.Range.Start) })
	last := sort.Search(len(a.Calendar), func(i int) bool { return a.Calendar[i].After(req.Range.End) })
	return append([]time.Time(nil), a.Calendar[first:last]...), nil
}
