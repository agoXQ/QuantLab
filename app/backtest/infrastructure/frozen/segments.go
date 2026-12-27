package frozen

import (
	"context"
	"slices"
	"sort"
	"strings"
	"unsafe"

	m "github.com/agoXQ/QuantLab/app/backtest/domain/marketdata"
	"github.com/agoXQ/QuantLab/pkg/replaymetrics"
)

// For up to four blocks, the first group goes straight to the output map
// and the last one is copied from gob scratch. Hold only the middle groups.
type segmentSlot struct {
	code   string
	middle [2][]m.Bar
	last   int
}

const (
	segmentDisabled int64 = 1 + iota
	segmentNoOwner
	segmentPool
	segmentShape
	segmentBudget
	segmentFallback
)

func segmentCharge(n int) int64 {
	const slot = int64(unsafe.Sizeof(segmentSlot{}))
	const header = int64(unsafe.Sizeof([]segmentSlot{}))
	if n <= 0 || int64(n) > (spareLimit-header)/slot {
		return 0
	}
	return (int64(n)*slot + header + 8191) &^ 8191
}

func (p part) overlaps(q m.BarsRequest) bool {
	return !p.End.Before(q.Range.Start) && !p.Start.After(q.Range.End)
}

// Plan using manifest metadata only. The reader budget owns the slot
// reservation through EndWindow, including after a fallback to direct output.
func (o *blockOutput) planSegments(ctx context.Context, parts []part, verified bool) int64 {
	disabled := !o.fast || replaymetrics.Disabled(ctx, "segments")
	if o.stats == nil && (disabled || !verified) {
		return 0
	}
	count := 0
	for i, p := range parts {
		if p.overlaps(o.q) {
			count++
			o.finalPart = i + 1
		}
	}
	if o.stats != nil {
		o.stats.Parts = int64(count)
	}
	switch {
	case disabled:
		return segmentDisabled
	case o.window == nil:
		return segmentNoOwner
	case !verified || len(o.q.StockCodes) != len(o.bars):
		return segmentPool
	case count < 3 || count > 4:
		return segmentShape
	}
	size := segmentCharge(len(o.q.StockCodes))
	if size == 0 || !o.window.reserveSpare(size) {
		return segmentBudget
	}
	o.slots = make([]segmentSlot, len(o.q.StockCodes))
	for i, code := range o.q.StockCodes {
		o.slots[i].code = code
	}
	slices.SortFunc(o.slots, func(a, b segmentSlot) int { return strings.Compare(a.code, b.code) })
	if o.stats != nil {
		o.stats.Slots = int64(len(o.slots))
		o.stats.Reserved = size
	}
	return 0
}

// Slots are ordered independently of the caller's stock order. A second
// group in one block or an impossible shape must not replace earlier rows.
func (o *blockOutput) nextSlot(code string) *segmentSlot {
	// Dense, sorted pools ordinarily need only one comparison. The
	// cursor is a hint; check the complete code again on every lookup.
	i := o.nextCode
	if i >= len(o.slots) || o.slots[i].code != code {
		i = sort.Search(len(o.slots), func(i int) bool { return o.slots[i].code >= code })
	}
	if i == len(o.slots) || o.slots[i].code != code || o.slots[i].last == o.currentPart {
		return nil
	}
	o.nextCode = i + 1
	slot := &o.slots[i]
	slot.last = o.currentPart
	return slot
}

// addSegment consumes an entire, already filtered stock group, or none.
// Never keep a slice over gob's temporary buffer.
func (o *blockOutput) addSegment(code string, rows []m.Bar) bool {
	slot := o.nextSlot(code)
	if slot == nil {
		return false
	}
	if len(o.bars[code]) == 0 {
		first := make([]m.Bar, len(rows))
		copy(first, rows)
		o.bars[code] = first
	} else if o.currentPart == o.finalPart {
		o.merge(slot, rows)
		return true
	} else {
		i := 0
		if slot.middle[0] != nil {
			i++
		}
		if slot.middle[i] != nil {
			return false
		}
		slot.middle[i] = make([]m.Bar, len(rows))
		copy(slot.middle[i], rows)
		if o.stats != nil {
			o.stats.Buffered += int64(len(rows))
		}
	}
	if o.stats != nil {
		o.stats.Allocations++
	}
	return true
}

func (o *blockOutput) merge(slot *segmentSlot, last []m.Bar) {
	first := o.bars[slot.code]
	n := len(first) + len(slot.middle[0]) + len(slot.middle[1]) + len(last)
	merged := make([]m.Bar, n)
	cursor := copy(merged, first)
	for _, fragment := range slot.middle {
		cursor += copy(merged[cursor:], fragment)
	}
	copy(merged[cursor:], last)
	o.bars[slot.code] = merged
	slot.middle = [2][]m.Bar{}
	if o.stats != nil {
		o.stats.Allocations++
		o.stats.Moved += int64(cursor)
		o.stats.Copied += int64(n)
	}
}

// Stocks absent in the last block can still have middle groups. Flush those
// at EOF, or before a malformed grouping switches this call to direct output.
func (o *blockOutput) finishSegments(ctx context.Context) error {
	for i := range o.slots {
		slot := &o.slots[i]
		if slot.middle[0] != nil {
			if err := ctx.Err(); err != nil {
				return readError(err)
			}
			o.merge(slot, nil)
		}
	}
	o.slots = nil
	return nil
}

func (o *blockOutput) fallbackSegments(ctx context.Context) error {
	if o.slots == nil {
		return nil
	}
	if o.stats != nil {
		o.stats.Reason = segmentFallback
	}
	return o.finishSegments(ctx)
}

// A carry hit is the first block only. Keep cursors on the stack; each
// eligible run is copied into an exact, independent slice even across pages.
type tailCursor struct {
	page *tailPage
	i    int
}

func (c *tailCursor) peek() *m.Bar {
	for c.page != nil && c.i >= c.page.size {
		c.page = c.page.next
		c.i = 0
	}
	if c.page == nil {
		return nil
	}
	return &c.page.rows[c.i]
}

func (o *blockOutput) consumeTail(ctx context.Context, first *tailPage) (int64, error) {
	var used int64
	pos := tailCursor{page: first}
	rng := o.q.Range
	for {
		b := pos.peek()
		if b == nil {
			return used, nil
		}
		if pos.i == 0 {
			if err := ctx.Err(); err != nil {
				return 0, readError(err)
			}
		}
		code := b.StockCode
		if _, ok := o.bars[code]; !ok || b.TradeDate.Before(rng.Start) || b.TradeDate.After(rng.End) {
			pos.i++
			continue
		}
		if o.slots == nil {
			o.appendOne(*b)
			used++
			pos.i++
			continue
		}
		if o.nextSlot(code) == nil {
			if err := o.fallbackSegments(ctx); err != nil {
				return 0, err
			}
			continue // retry the first unconsumed row in direct mode
		}
		// A backwards timestamp breaks the run. On the next iteration
		// the same stock in this block will trigger direct mode.
		end, n, prev := pos, 0, b.TradeDate
		for row := end.peek(); row != nil && row.StockCode == code; row = end.peek() {
			if row.TradeDate.Before(prev) || row.TradeDate.After(rng.End) {
				break
			}
			if end.i == 0 {
				if err := ctx.Err(); err != nil {
					return 0, readError(err)
				}
			}
			prev = row.TradeDate
			n++
			end.i++
		}
		rows := make([]m.Bar, n)
		for i := 0; i < n; {
			chunk := copy(rows[i:], pos.page.rows[pos.i:pos.page.size])
			pos.i += chunk
			i += chunk
			pos.peek()
		}
		o.bars[code] = rows
		used += int64(n)
		if o.stats != nil {
			o.stats.Allocations++
			o.stats.Materialized += int64(n)
			o.stats.Segments++
		}
	}
}
