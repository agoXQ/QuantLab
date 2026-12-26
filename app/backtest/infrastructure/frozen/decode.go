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

// blockOutput is local to one call. Rows from gob's scratch space are
// always copied before the next Decode, even if a full group fits.
type blockOutput struct {
	q      m.BarsRequest
	bars   map[string][]m.Bar
	window *windowState
	save   bool
	fast   bool
}

func (o *blockOutput) decode(ctx context.Context, raw []byte) (err error) {
	z, e := zlib.NewReader(bytes.NewReader(raw))
	if e != nil {
		return corrupt
	}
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
		used += int64(o.consume(ctx, bars))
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

func (o *blockOutput) consume(ctx context.Context, bars []m.Bar) int {
	if len(bars) == 0 {
		return 0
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
		used := 0
		for _, b := range bars {
			if _, ok := o.bars[b.StockCode]; !ok || b.TradeDate.Before(rng.Start) {
				continue
			}
			if b.TradeDate.After(rng.End) {
				o.keep(ctx, b)
				continue
			}
			o.bars[b.StockCode] = append(o.bars[b.StockCode], b)
			used++
		}
		return used
	}
	dst, ok := o.bars[code]
	if !ok {
		return 0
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
		need := len(dst) + hi - lo
		if need > cap(dst) {
			size := need
			if o.window != nil && need >= 12 && need < 60 && hi == len(bars) && bars[hi-1].TradeDate.Before(rng.End) {
				// Bound speculative space separately from the rows we actually saw.
				if o.window.reserveSpare(int64(60-need) * barBytes) {
					size = 60
				}
			}
			next := make([]m.Bar, len(dst), size)
			copy(next, dst)
			dst = next
		}
		o.bars[code] = append(dst, bars[lo:hi]...)
	}
	for i := hi; o.save && i < len(bars); i++ {
		o.keep(ctx, bars[i])
	}
	return hi - lo
}
