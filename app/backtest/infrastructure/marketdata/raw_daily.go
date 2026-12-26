package marketdata

import (
	"context"
	"errors"
	"fmt"
	"slices"

	dommarket "github.com/agoXQ/QuantLab/app/backtest/domain/marketdata"
	"github.com/agoXQ/QuantLab/app/market/domain/marketbar"
	"github.com/agoXQ/QuantLab/pkg/replaymetrics"
)

type rawDailyRepository interface {
	StreamRawDaily(context.Context, marketbar.BatchRangeQuery, func(marketbar.RawDailyRow) error) (bool, error)
}

func rawBar(r marketbar.RawDailyRow) dommarket.Bar {
	return dommarket.Bar{StockCode: r.StockCode, TradeDate: r.TradeDate, Open: r.Open, High: r.High, Low: r.Low, Close: r.Close, Volume: r.Volume, Amount: r.Amount}
}

// dailyBatch is private to one request. On success its slices become
// the actual output. No capacity is reserved for absent securities.
type dailyBatch struct {
	bars                    map[string][]dommarket.Bar
	days                    int
	capacity, peak, overlap int
}

func (b *dailyBatch) append(row marketbar.RawDailyRow) error {
	bars := b.bars[row.StockCode]
	if len(bars) == cap(bars) {
		old := cap(bars)
		if old >= b.days {
			return fmt.Errorf("raw daily count exceeds window for %s", row.StockCode)
		}
		next := min(max(1, old*2), b.days)
		b.peak = max(b.peak, b.capacity+next)
		b.overlap = max(b.overlap, old+next)
		b.capacity += next - old
		grown := make([]dommarket.Bar, len(bars), next)
		copy(grown, bars)
		bars = grown
	}
	b.bars[row.StockCode] = append(bars, rawBar(row))
	return nil
}

// Retain the intermediate DTO experiment as a separate comparison. The
// normal fast path never holds both a DTO batch and a converted batch.
func (b *dailyBatch) copyRows(ctx context.Context, repo rawDailyRepository, q marketbar.BatchRangeQuery) (bool, error) {
	rows := make(map[string][]marketbar.RawDailyRow, len(q.StockCodes))
	handled, err := repo.StreamRawDaily(ctx, q, func(row marketbar.RawDailyRow) error {
		if len(rows[row.StockCode]) >= b.days {
			return errors.New("raw daily count exceeds window")
		}
		rows[row.StockCode] = append(rows[row.StockCode], row)
		return nil
	})
	if err != nil {
		return false, err
	}
	if !handled && len(rows) > 0 {
		return false, errors.New("partial raw daily result")
	}
	for code, stock := range rows {
		bars := make([]dommarket.Bar, len(stock))
		for i, row := range stock {
			bars[i] = rawBar(row)
		}
		b.bars[code] = bars
		b.capacity += len(bars)
	}
	b.peak = b.capacity
	return handled, nil
}

// Limit slack retained across batches without reserving ahead of demand.
// A full 5,166 x 60-day window has only 20,664 spare entries. Sparse
// populations at the 33/65-day growth boundaries can otherwise retain
// over 20/44 MiB of unused Bar storage on a 64-bit process.
const maxWindowSpareBars = 1 << 15

type windowStorage struct{ live, spare int }

func (w *windowStorage) replace(previous, bars []dommarket.Bar) {
	w.live += cap(bars) - cap(previous)
	w.spare += cap(bars) - len(bars) - (cap(previous) - len(previous))
}

// Release the old references one stock at a time. A full slice expression
// would hide capacity while keeping the larger backing allocation alive.
func (b *dailyBatch) compact() int64 {
	var count int64
	for code, bars := range b.bars {
		if len(bars) == cap(bars) {
			continue
		}
		count++
		b.peak = max(b.peak, b.capacity+len(bars))
		b.overlap = max(b.overlap, cap(bars)+len(bars))
		tight := make([]dommarket.Bar, len(bars))
		copy(tight, bars)
		b.bars[code] = tight
		b.capacity -= cap(bars) - len(bars)
	}
	return count
}

func streamBatch(ctx context.Context, repo rawDailyRepository, q marketbar.BatchRangeQuery, out map[string][]dommarket.Bar, window *windowStorage) (bool, error) {
	batch := dailyBatch{bars: make(map[string][]dommarket.Bar, len(q.StockCodes)), days: q.RawDailyDays()}
	fill := !replaymetrics.Disabled(ctx, "fill")
	var handled bool
	var err error
	if fill {
		handled, err = repo.StreamRawDaily(ctx, q, batch.append)
	} else {
		handled, err = batch.copyRows(ctx, repo, q)
	}
	if err != nil {
		return false, err
	}
	if err := ctx.Err(); err != nil {
		return false, err
	}
	if !handled {
		if len(batch.bars) != 0 {
			return false, errors.New("partial raw daily result")
		}
		return false, nil
	}
	var order dailyOrder
	var actual, converted int
	for _, bars := range batch.bars {
		if err := order.restore(bars); err != nil {
			return false, err
		}
		actual += len(bars)
	}
	if window.spare+batch.capacity-actual > maxWindowSpareBars {
		replaymetrics.Add(ctx, "ordinary_compacted", batch.compact())
	}
	replaymetrics.Max(ctx, "ordinary_window_peak", int64(window.live+batch.peak))
	// The repository normalizes its query, but the original adapter looks
	// up the exact requested keys and overwrites repeated cross-batch keys.
	for _, code := range q.StockCodes {
		bars := batch.bars[code]
		if bars == nil {
			bars = []dommarket.Bar{}
		}
		window.replace(out[code], bars)
		converted += len(bars)
		out[code] = bars
	}
	if fill {
		replaymetrics.Add(ctx, "ordinary_filled", 1)
	}
	replaymetrics.Add(ctx, "ordinary_rows", int64(converted))
	replaymetrics.Add(ctx, "ordinary_capacity", int64(batch.capacity))
	replaymetrics.Add(ctx, "ordinary_unused", int64(batch.capacity-actual))
	replaymetrics.Max(ctx, "ordinary_overlap_peak", int64(batch.overlap))
	order.record(ctx)
	return true, nil
}

// Restore the per-stock order required by ApplySessions before it uses
// binary search to clip the listing and delisting boundaries.
type dailyOrder struct{ asc, desc, mixed int64 }

func (o *dailyOrder) restore(bars []dommarket.Bar) error {
	if len(bars) == 0 {
		return nil
	}
	asc, desc := true, true
	for i := 1; i < len(bars); i++ {
		cmp := bars[i].TradeDate.Compare(bars[i-1].TradeDate)
		asc = asc && cmp > 0
		desc = desc && cmp < 0
		if !asc && !desc {
			break
		}
	}
	switch {
	case asc:
		o.asc++
		return nil
	case desc:
		o.desc++
		slices.Reverse(bars)
		return nil
	default:
		o.mixed++
		slices.SortFunc(bars, func(a, b dommarket.Bar) int { return a.TradeDate.Compare(b.TradeDate) })
		for i := 1; i < len(bars); i++ {
			if !bars[i-1].TradeDate.Before(bars[i].TradeDate) {
				return fmt.Errorf("duplicate raw daily date for %s: %s", bars[i].StockCode, bars[i].TradeDate.Format("2006-01-02"))
			}
		}
		return nil
	}
}

func (o dailyOrder) record(ctx context.Context) {
	replaymetrics.Add(ctx, "ordinary_asc", o.asc)
	replaymetrics.Add(ctx, "ordinary_desc", o.desc)
	replaymetrics.Add(ctx, "ordinary_mixed", o.mixed)
}
