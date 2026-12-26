package marketbar

import (
	"strings"
	"time"

	"github.com/agoXQ/QuantLab/app/market/domain/valueobject"
)

// RawDailyRow contains only the unadjusted fields a replay consumes.
type RawDailyRow struct {
	StockCode              string
	TradeDate              time.Time
	Open, High, Low, Close float64
	Volume                 int64
	Amount                 float64
}

// BoundedDailyDays is zero if a unique daily range could exceed Limit.
// Only UTC midnights have an unambiguous correspondence to our DATE binds.
func (q BatchRangeQuery) BoundedDailyDays() int {
	if q.Period != valueobject.PeriodDay || q.Limit <= 0 || strings.TrimSpace(q.DataVersion) == "" {
		return 0
	}
	start, end := q.Range.Start, q.Range.End
	for _, d := range []time.Time{start, end} {
		_, offset := d.Zone()
		if d.IsZero() || d.Year() < 1 || d.Year() > 9999 || offset != 0 || d.Hour() != 0 || d.Minute() != 0 || d.Second() != 0 || d.Nanosecond() != 0 {
			return 0
		}
	}
	// Avoid time.Duration saturation on very long ranges.
	days := (end.Unix()-start.Unix())/86400 + 1
	if days < 1 || days > int64(q.Limit) {
		return 0
	}
	return int(days)
}

// RawDailyDays bounds the opt-in stream, not the general batch API.
func (q BatchRangeQuery) RawDailyDays() int {
	if len(q.StockCodes) == 0 || len(q.StockCodes) > 128 {
		return 0
	}
	n := q.BoundedDailyDays()
	if n > 128 {
		return 0
	}
	return n
}
