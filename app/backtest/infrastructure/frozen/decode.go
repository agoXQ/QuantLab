package frozen

import (
	"bytes"
	"compress/zlib"
	"context"
	"encoding/gob"
	"io"
	"time"

	m "github.com/agoXQ/QuantLab/app/backtest/domain/marketdata"
	"github.com/agoXQ/QuantLab/pkg/replaymetrics"
)

// blockOutput is local to one LoadBars call. Rows from gob's scratch space are
// always copied before the next Decode, even if a full group fits.
type blockOutput struct {
	q                      m.BarsRequest
	bars                   map[string][]m.Bar
	window                 *windowState
	save                   bool
	fast                   bool
	stats                  *replaymetrics.WindowStats
	slots                  []segmentSlot
	currentPart, finalPart int
	nextCode               int
}

func (o *blockOutput) decode(ctx context.Context, raw []byte) error {
	z, e := zlib.NewReader(bytes.NewReader(raw))
	if e != nil {
		return corrupt
	}
	return o.decodeStream(ctx, z)
}

func (o *blockOutput) decodeStream(ctx context.Context, z io.ReadCloser) (err error) {
	defer func() {
		if closeErr := z.Close(); closeErr != nil && err == nil {
			err = corrupt
		}
	}()
	var meter *inflateMeter
	var input io.Reader = z
	if replaymetrics.Enabled(ctx) {
		meter = &inflateMeter{Reader: z}
		input = meter
	}
	dec := gob.NewDecoder(input)
	var decoded, used int64
	var bars []m.Bar
	for {
		if err := ctx.Err(); err != nil {
			return readError(err)
		}
		// gob omits zero values and merges into pre-existing slice elements.
		if !o.fast || cap(bars) > 64 {
			bars = nil
		} else {
			clear(bars[:cap(bars)])
			bars = bars[:0]
		}
		var e error
		if meter != nil {
			start := time.Now()
			e = dec.Decode(&bars)
			meter.gob += time.Since(start).Nanoseconds()
		} else {
			e = dec.Decode(&bars)
		}
		if e == io.EOF {
			break
		}
		if e != nil {
			return corrupt
		}
		decoded += int64(len(bars))
		if o.stats != nil {
			o.stats.Decoded += int64(len(bars))
		}
		n, e := o.consume(ctx, bars)
		if e != nil {
			return e
		}
		used += int64(n)
	}
	if meter != nil {
		meter.report(ctx, decoded, used)
	}
	return nil
}

func (o *blockOutput) keep(ctx context.Context, b m.Bar) {
	if o.save && !o.window.save(b) {
		o.window.dropTail()
		o.save = false
		replaymetrics.Add(ctx, "cache_rejections", 1)
		replaymetrics.Add(ctx, "cache_reject_save", 1)
	}
}

func (o *blockOutput) appendOne(b m.Bar) {
	// A mixed group or a split tail may follow an exact, already merged
	// prefix. Native append can double that prefix outside the window budget.
	if o.window != nil {
		if o.stats != nil {
			o.stats.Materialized++
		}
		o.appendGroup(b.StockCode, []m.Bar{b}, false)
		return
	}
	dst := o.bars[b.StockCode]
	if o.stats != nil {
		o.stats.Materialized++
		if len(dst) == cap(dst) {
			o.stats.Allocations++
			o.stats.Moved += int64(len(dst))
		}
	}
	o.bars[b.StockCode] = append(dst, b)
}

func (o *blockOutput) consume(ctx context.Context, bars []m.Bar) (int, error) {
	if len(bars) == 0 {
		return 0, nil
	}
	code := bars[0].StockCode
	ordered := o.fast
	if ordered {
		for i := 1; i < len(bars); i++ {
			if bars[i].StockCode != code || bars[i].TradeDate.Before(bars[i-1].TradeDate) {
				ordered = false
				break
			}
		}
	}
	rng := o.q.Range
	if !ordered {
		if err := o.fallbackSegments(ctx); err != nil {
			return 0, err
		}
		used := 0
		for _, b := range bars {
			if _, ok := o.bars[b.StockCode]; !ok || b.TradeDate.Before(rng.Start) {
				continue
			}
			if b.TradeDate.After(rng.End) {
				o.keep(ctx, b)
				continue
			}
			o.appendOne(b)
			used++
		}
		return used, nil
	}
	if _, ok := o.bars[code]; !ok {
		return 0, nil
	}
	lo := 0
	for lo < len(bars) && bars[lo].TradeDate.Before(rng.Start) {
		lo++
	}
	hi := lo
	for hi < len(bars) && !bars[hi].TradeDate.After(rng.End) {
		hi++
	}
	if hi > lo {
		if o.stats != nil {
			o.stats.Segments++
			o.stats.Materialized += int64(hi - lo)
		}
		if o.slots == nil || !o.addSegment(code, bars[lo:hi]) {
			if err := o.fallbackSegments(ctx); err != nil {
				return 0, err
			}
			o.appendGroup(code, bars[lo:hi], hi == len(bars))
		}
	}
	for i := hi; o.save && i < len(bars); i++ {
		o.keep(ctx, bars[i])
	}
	return hi - lo, nil
}

func (o *blockOutput) appendGroup(code string, rows []m.Bar, complete bool) {
	dst := o.bars[code]
	need := len(dst) + len(rows)
	if need > cap(dst) {
		size := need
		if o.window != nil && need >= 12 && need < 60 && complete && rows[len(rows)-1].TradeDate.Before(o.q.Range.End) {
			// Bound speculative space separately from the rows we actually saw.
			if o.window.reserveSpare(int64(60-need) * barBytes) {
				size = 60
			}
		}
		if o.stats != nil {
			o.stats.Allocations++
			o.stats.Moved += int64(len(dst))
		}
		next := make([]m.Bar, len(dst), size)
		copy(next, dst)
		dst = next
	}
	o.bars[code] = append(dst, rows...)
}
