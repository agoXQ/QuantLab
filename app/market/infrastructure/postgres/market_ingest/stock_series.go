package marketingest

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"time"
)

type StockSeriesQuery struct {
	Code, Period, Adjustment, To             string
	Limit                                    int
	Before, Version, EffectiveTo, AnchorDate string
}

type stockSeriesPage struct {
	Code        string     `json:"code"`
	Source      string     `json:"source"`
	Period      string     `json:"period"`
	Adjustment  string     `json:"adjustment"`
	Version     string     `json:"version"`
	EffectiveTo string     `json:"effective_to"`
	AnchorDate  *string    `json:"anchor_date"`
	Items       []stockBar `json:"items"`
	NextBefore  *string    `json:"next_before"`
}

type stockWindow struct {
	days     []stockQuote
	previous *stockQuote
	calendar map[string]bool
}

// Scan newest first, stopping at the previous period's last trade. The
// running key survives batch boundaries, including suspensions and holidays.
func (s stockSnapshot) window(ctx context.Context, end string, q StockSeriesQuery, anchorOnly bool) (stockWindow, error) {
	var w stockWindow
	upper, _ := time.Parse(time.DateOnly, end)
	_, periodEnd := periodBounds(upper, q.Period)
	factors := q.Adjustment != "none"
	var last string
	count := 0
	for end >= s.listed {
		// Batch sizes are upper bounds, not assumptions about which dates
		// trade. Reduce the last batch as soon as earlier periods are complete.
		remaining := q.Limit - count
		batch := max(14, remaining*7/5+7)
		switch {
		case anchorOnly:
			batch = 14
		case q.Period == "week":
			batch = remaining*7 + 14
		case q.Period == "month":
			batch = remaining*31 + 38
		}
		batch = min(366, batch)
		start := max(s.listed, upper.AddDate(0, 0, 1-batch).Format(time.DateOnly))
		cal, err := stockCalendar(ctx, s.tx, start, periodEnd.Format(time.DateOnly))
		if err != nil {
			return w, err
		}
		if w.calendar == nil {
			w.calendar = cal
		}
		days, err := s.days(ctx, start, end, factors)
		if err != nil {
			return w, err
		}
		for ; upper.Format(time.DateOnly) >= start; upper = upper.AddDate(0, 0, -1) {
			date := upper.Format(time.DateOnly)
			open, known := cal[date]
			if !known || (!open && len(days[date].price.values) > 0) {
				return w, fmt.Errorf("%w（%s）", ErrSeriesGap, date)
			}
			if !open {
				continue
			}
			d, err := days[date].quote(date, factors)
			if err != nil {
				return w, err
			}
			if d == nil {
				continue
			}
			key, _ := periodBounds(upper, q.Period)
			if k := key.Format(time.DateOnly); k != last {
				count++
				if count > q.Limit {
					w.previous = d
					return w, nil
				}
				last = k
			}
			w.days = append(w.days, *d)
			if anchorOnly {
				return w, nil
			}
		}
		end = upper.Format(time.DateOnly)
		periodEnd = upper
	}
	return w, nil
}

func (c StockChart) StockSeries(ctx context.Context, q StockSeriesQuery, now time.Time) (json.RawMessage, error) {
	effective, cutoff := stockPublicationLimit(now, q.To)
	if q.Before != "" {
		if q.EffectiveTo > effective {
			return nil, ErrSeriesChanged
		}
		effective = q.EffectiveTo
		if q.To != "" {
			_, cutoff = stockPublicationLimit(now, effective)
		}
	}
	tx, err := c.dashboard.DB.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	s, err := resolveStock(ctx, tx, q.Code, effective, cutoff)
	if err != nil {
		return nil, err
	}
	page := stockSeriesPage{Code: s.code, Source: DailySource, Period: q.Period, Adjustment: q.Adjustment, Version: strconv.FormatInt(s.version, 10),
		EffectiveTo: effective, Items: []stockBar{}}
	if q.Version != "" && q.Version != page.Version {
		return nil, ErrSeriesChanged
	}
	if s.listed == "" {
		if err := tx.QueryRowContext(ctx, `SELECT coalesce(min(trade_date)::text,'') FROM market_ingest.session
    WHERE source='daoshare' AND trade_date<=$1`, effective).Scan(&s.listed); err != nil {
			return nil, err
		}
		if s.listed == "" {
			return nil, ErrSeriesGap
		}
	}
	w, err := s.window(ctx, effective, q, q.Before != "")
	if err != nil {
		return nil, err
	}
	if len(w.days) == 0 {
		if q.Before != "" {
			return nil, ErrSeriesChanged
		}
		return json.Marshal(page)
	}
	anchor := w.days[0]
	page.AnchorDate = &anchor.Date
	if q.Before != "" {
		if q.AnchorDate != anchor.Date || q.Before > anchor.Date {
			return nil, ErrSeriesChanged
		}
		before, _ := time.Parse(time.DateOnly, q.Before)
		w, err = s.window(ctx, before.AddDate(0, 0, -1).Format(time.DateOnly), q, false)
		if err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	slices.Reverse(w.days)
	page.Items, err = stockBars(w.days, w.previous, q.Period, q.Adjustment, effective, anchor.Factor, w.calendar)
	if err != nil {
		return nil, err
	}
	if w.previous != nil && len(page.Items) > 0 {
		page.NextBefore = &page.Items[0].PeriodStart
	}
	return json.Marshal(page)
}
