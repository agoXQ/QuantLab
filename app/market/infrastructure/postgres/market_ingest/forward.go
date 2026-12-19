package marketingest

import (
	"context"
	"strings"
	"time"
)

// ForwardOpen only accepts the opening field of the first complete minute.
// Never substitute its close or a later minute.
func (c StockChart) ForwardOpen(ctx context.Context, symbol, day string) (float64, error) {
	if c.provider == nil || !validChartSymbol(symbol) {
		return 0, ErrIntradayNotConfigured
	}
	r, e := c.provider.Call(ctx, "stk_mins", map[string]any{"ts_code": symbol, "freq": "1min", "start_date": day + " 09:30:00", "end_date": day + " 09:31:00"}, "ts_code,trade_time,open")
	if e != nil {
		return 0, e
	}
	a, b, d := r.Data.Index("ts_code"), r.Data.Index("trade_time"), r.Data.Index("open")
	if min(a, b, d) >= 0 && !r.Data.HasMore {
		for _, row := range r.Data.Items {
			if len(row) > max(a, b, d) && row[a] == symbol && row[b] == day+" 09:31:00" {
				if p, ok := row[d].(float64); ok && p > 0 {
					return p, nil
				}
			}
		}
	}
	return 0, ErrIntradayNotConfigured
}

// Poll once per distinct symbol and minute. Reuse the market provider's budget.
func (c StockChart) ForwardQuotes(ctx context.Context, codes []string, now time.Time) (map[string]float64, time.Time, error) {
	if c.provider == nil {
		return nil, time.Time{}, ErrIntradayNotConfigured
	}
	prices := map[string]float64{}
	day := now.Format(time.DateOnly)
	stamp := now
	for _, code := range codes {
		if len(code) != 6 {
			continue
		}
		symbol := code + ".SZ"
		if strings.HasPrefix(code, "6") {
			symbol = code + ".SH"
		} else if strings.ContainsAny(code[:1], "489") {
			symbol = code + ".BJ"
		}
		item, e := c.cache.Take("forward/"+symbol+"/"+now.Format("200601021504"), func() (any, error) { return c.fetchMinutes(ctx, symbol, day) })
		if e != nil {
			return nil, time.Time{}, e
		}
		ticks := item.([]minutePoint)
		if len(ticks) == 0 {
			continue
		}
		v := ticks[len(ticks)-1]
		t, e := time.ParseInLocation("2006-01-02 15:04", day+" "+v.Time, now.Location())
		if e != nil || t.After(now) || now.Sub(t) > 3*time.Minute {
			continue
		}
		if t.Before(stamp) {
			stamp = t
		}
		prices[code] = v.Price
	}
	return prices, stamp, nil
}
