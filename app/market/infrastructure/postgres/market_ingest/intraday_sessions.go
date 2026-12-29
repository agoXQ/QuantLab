package marketingest

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"time"

	"github.com/agoXQ/QuantLab/app/market/infrastructure/provider/tushare"
)

var ErrCalendarUnavailable = errors.New("交易日历暂不可用")

type intradayDate struct {
	Date      string `json:"date"`
	Suspended bool   `json:"suspended"`
}

type intradaySchedule struct {
	Code       string         `json:"code"`
	AsOf       string         `json:"as_of"`
	ServerTime string         `json:"server_time"`
	Days       []intradayDate `json:"days"`
}

func fiveSessions(calendar map[string]bool, end time.Time) []intradayDate {
	days := make([]intradayDate, 0, 5)
	for d := end; len(days) < 5; d = d.AddDate(0, 0, -1) {
		date := d.Format(time.DateOnly)
		open, ok := calendar[date]
		if !ok {
			return nil
		}
		if open {
			days = append(days, intradayDate{Date: date})
		}
	}
	slices.Reverse(days)
	return days
}

func (c StockChart) IntradaySessions(ctx context.Context, code, to string, now time.Time) (json.RawMessage, error) {
	local := now.In(shanghai)
	today := local.Format(time.DateOnly)
	if to == "" {
		to = today
	}
	end, err := time.Parse(time.DateOnly, to)
	if err != nil || to > today {
		return nil, ErrCalendarUnavailable
	}
	if to == today && local.Format("15:04") < "09:30" {
		end = end.AddDate(0, 0, -1)
	}
	// Include weekends and holiday blocks without inferring any trading days.
	start := end.AddDate(0, 0, -30)
	first, last := start.Format(time.DateOnly), end.Format(time.DateOnly)
	tx, err := c.dashboard.DB.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	snap, err := resolveStock(ctx, tx, code, to, now)
	if err != nil {
		return nil, err
	}
	calendar, err := stockCalendar(ctx, tx, first, last)
	if err != nil {
		return nil, err
	}
	records, err := snap.days(ctx, first, last, false)
	if err != nil {
		return nil, err
	}
	// Release the transaction before any optional provider call.
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	days := fiveSessions(calendar, end)
	if days == nil {
		days, err = c.completeCalendar(ctx, start, end, calendar)
		if err != nil {
			return nil, err
		}
	}
	for i, d := range days {
		days[i].Suspended = records[d.Date].suspended()
	}
	return json.Marshal(intradaySchedule{Code: snap.code, AsOf: to, ServerTime: local.Format(time.RFC3339), Days: days})
}

func agreesWithCalendar(known, remote map[string]bool) bool {
	for day, open := range known {
		v, ok := remote[day]
		if !ok || v != open {
			return false
		}
	}
	return true
}

func (c StockChart) completeCalendar(ctx context.Context, start, end time.Time, known map[string]bool) ([]intradayDate, error) {
	if c.provider == nil || c.cache == nil {
		return nil, ErrCalendarUnavailable
	}
	value, err := c.cache.Take("trade_cal/SSE/"+end.Format(time.DateOnly), func() (any, error) {
		fetch, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		resp, err := c.provider.Call(fetch, "trade_cal", map[string]any{
			"exchange": "SSE", "start_date": start.Format("20060102"), "end_date": end.Format("20060102"),
		}, "cal_date,is_open")
		if err != nil {
			return nil, err
		}
		remote, err := parseCalendar(resp.Data, start, end)
		if err != nil || !agreesWithCalendar(known, remote) || fiveSessions(remote, end) == nil {
			return nil, ErrCalendarUnavailable
		}
		return remote, nil
	})
	if err != nil {
		return nil, err
	}
	// Recheck local data even on a cache hit or a joined in-flight call.
	remote := value.(map[string]bool)
	if !agreesWithCalendar(known, remote) {
		return nil, ErrCalendarUnavailable
	}
	return fiveSessions(remote, end), nil
}

func parseCalendar(data tushare.ResponseData, start, end time.Time) (map[string]bool, error) {
	date, state := data.Index("cal_date"), data.Index("is_open")
	if data.HasMore || min(date, state) < 0 || len(data.Items) != int(end.Sub(start)/(24*time.Hour))+1 {
		return nil, ErrCalendarUnavailable
	}
	calendar := make(map[string]bool, len(data.Items))
	for _, row := range data.Items {
		if len(row) <= max(date, state) {
			return nil, ErrCalendarUnavailable
		}
		raw, _ := row[date].(string)
		d, err := time.Parse("20060102", raw)
		key := d.Format(time.DateOnly)
		if _, dup := calendar[key]; dup || err != nil || d.Before(start) || d.After(end) {
			return nil, ErrCalendarUnavailable
		}
		switch row[state] {
		case "1", float64(1), true:
			calendar[key] = true
		case "0", float64(0), false:
			calendar[key] = false
		default:
			return nil, ErrCalendarUnavailable
		}
	}
	return calendar, nil
}
