package backtest

import (
	"context"
	"math"
	"time"

	bterr "github.com/agoXQ/QuantLab/app/backtest/domain/errors"
	md "github.com/agoXQ/QuantLab/app/backtest/domain/marketdata"
	"github.com/agoXQ/QuantLab/pkg/replaydata"
	"github.com/agoXQ/QuantLab/pkg/replaymetrics"
)

type replayWindowPolicy struct {
	detach, exact, share, trace bool
}

// Only verified frozen readers opt into the research path. Reusing a suffix
// alone says nothing about the lifetime of the map exposed to an executor.
func frozenPolicy(ctx context.Context, reuse windowReuser, format int) replayWindowPolicy {
	if _, ok := reuse.(interface{ FrozenReplayWindow() }); !ok || format != 2 {
		return replayWindowPolicy{}
	}
	return replayWindowPolicy{
		detach: !replaymetrics.Disabled(ctx, "detach"),
		exact:  !replaymetrics.Disabled(ctx, "exact"),
		share:  !replaymetrics.Disabled(ctx, "share"),
	}
}

// Indexing consumed the previous, runner-owned history. Move slice headers
// into that private table, leaving all externally visible maps untouched.
func privateWindowHistory(history, bars map[string][]md.Bar) map[string][]md.Bar {
	if history == nil || len(history) != 0 {
		history = make(map[string][]md.Bar, len(bars))
	}
	for code, rows := range bars {
		if len(rows) > 0 {
			history[code] = rows
		}
	}
	return history
}

// A replayDateTable belongs to one window. Values are absolute offsets;
// only immutable date positions can be shared, never the underlying prices.
type replayDateTable struct {
	code                             string
	offset                           int
	positions                        map[time.Time]int
	ordered                          bool
	lengthMiss, offsetMiss, dateMiss int64
}

func selectReplayDates(bars, history map[string][]md.Bar) replayDateTable {
	var code string
	var largest int
	for k, rows := range bars {
		if len(rows) > largest || len(rows) == largest && k < code {
			code, largest = k, len(rows)
		}
	}
	if largest == 0 {
		return replayDateTable{}
	}
	t := replayDateTable{code: code, offset: len(history[code]), positions: make(map[time.Time]int, largest), ordered: true}
	var prev time.Time
	rows := bars[code]
	for i := range rows {
		day := normalizeDate(rows[i].TradeDate)
		if i > 0 && !day.After(prev) {
			t.ordered = false
		}
		t.positions[day] = t.offset + i
		prev = day
	}
	return t
}

// Require an exact date-and-position match. In particular, a missing first
// date and an existing date with offset zero must never compare equal.
func (t *replayDateTable) lookup(code string, rows []md.Bar, offset int, stats *replaymetrics.WindowStats) map[time.Time]int {
	if t.positions == nil {
		return nil
	}
	if code == t.code {
		return t.positions
	}
	if len(rows) == 0 || !t.ordered {
		return nil
	}
	if len(t.positions) != len(rows) {
		t.lengthMiss++
		return nil
	}
	if offset != t.offset {
		t.offsetMiss++
		return nil
	}
	for i := range rows {
		stats.Verified++
		if j, ok := t.positions[normalizeDate(rows[i].TradeDate)]; !ok || j != offset+i {
			t.dateMiss++
			return nil
		}
	}
	stats.Shared++
	return t.positions
}

// mergeReplayWindow preserves the complete per-stock history for formulas.
// Only today's prices and orders use the date index. Its offsets refer to
// the combined slices even when the historical prefix isn't indexed.
func mergeReplayWindow(ctx context.Context, bars, history map[string][]md.Bar, skipHistory bool, policy replayWindowPolicy) (map[string]map[time.Time]int, bool, error) {
	// Keep suspended stocks in the close map, with no quote in this window.
	for code := range history {
		if _, ok := bars[code]; !ok {
			bars[code] = nil
		}
	}
	out := make(map[string]map[time.Time]int, len(bars))
	trace := policy.trace
	var stats replaymetrics.WindowStats
	if trace {
		stats = windowShape(bars)
		replaymetrics.EmitWindow(ctx, "beforeMerge", stats)
	}
	var dates replayDateTable
	if skipHistory && policy.share {
		dates = selectReplayDates(bars, history)
		if dates.positions != nil {
			stats.Built = int64(len(bars[dates.code]))
		}
	}
	var indexed, oldRows, processed int
	var exact int64
	for code, current := range bars {
		if trace && processed == len(bars)/2 {
			replaymetrics.EmitWindow(ctx, "mergeHalf", stats)
		}
		offset := 0
		if previous := history[code]; len(previous) > 0 {
			oldRows += len(previous)
			if policy.exact && len(current) > math.MaxInt-len(previous) {
				return nil, false, bterr.ErrInvalidConfig
			}
			n := len(previous) + len(current)
			if policy.exact && n > cap(previous) {
				merged := make([]md.Bar, n)
				copy(merged, previous)
				copy(merged[len(previous):], current)
				bars[code] = merged
				exact++
			} else {
				bars[code] = append(previous, current...)
			}
			if trace {
				recordReplayMerge(&stats, previous, current, bars[code])
			}
			delete(history, code)
			if skipHistory {
				offset = len(previous)
			} else {
				current = bars[code]
			}
		}
		m := dates.lookup(code, current, offset, &stats)
		if m == nil {
			m = make(map[time.Time]int, len(current))
			for i := range current {
				m[normalizeDate(current[i].TradeDate)] = offset + i
			}
			stats.Built += int64(len(current))
			if dates.positions != nil && len(current) != 0 {
				stats.Misses++
			}
		}
		indexed += len(current)
		out[code] = m
		processed++
	}
	if trace {
		replaymetrics.EmitWindow(ctx, "indexed", stats)
	}
	replaymetrics.Add(ctx, "index_rows", int64(indexed))
	replaymetrics.Add(ctx, "history_rows", int64(oldRows))
	if replaymetrics.Enabled(ctx) {
		replaymetrics.Add(ctx, "window_shares", stats.Shared)
		replaymetrics.Add(ctx, "window_index_built", stats.Built)
		replaymetrics.Add(ctx, "window_index_verified", stats.Verified)
		replaymetrics.Add(ctx, "window_length_miss", dates.lengthMiss)
		replaymetrics.Add(ctx, "window_offset_miss", dates.offsetMiss)
		replaymetrics.Add(ctx, "window_date_miss", dates.dateMiss)
		if dates.positions != nil && !dates.ordered {
			replaymetrics.Add(ctx, "window_invalid_template", 1)
		}
	}
	if exact > 0 {
		replaymetrics.Add(ctx, "window_exact", exact)
	}
	return out, indexed > 0 || oldRows > 0, nil
}

func recordReplayMerge(stats *replaymetrics.WindowStats, previous, current, merged []md.Bar) {
	stats.Rows += int64(len(previous))
	stats.Capacity += int64(cap(merged) - cap(current))
	stats.Copied += int64(len(current))
	if len(merged) > cap(previous) {
		stats.Allocations++
		stats.Moved += int64(len(previous))
	}
}

func windowDay(day time.Time) int64 {
	y, m, d := day.Date()
	return int64(y*10000 + int(m)*100 + d)
}

// Shape scans are only requested by the isolated per-window observer.
func windowShape(bars map[string][]md.Bar) replaymetrics.WindowStats {
	s := replaymetrics.WindowStats{Stocks: int64(len(bars))}
	for _, b := range bars {
		s.Rows += int64(len(b))
		s.Capacity += int64(cap(b))
	}
	return s
}

// A private table may be overwritten, one entry at a time. Always copy
// the retained tail so it cannot keep the old backing array alive.
func copyWindowHistory(ctx context.Context, bars map[string][]md.Bar, lookback int, private bool) (map[string][]md.Bar, int64) {
	var aliases int64
	trace := replaymetrics.HasWindowSink(ctx)
	var s replaymetrics.WindowStats
	if trace {
		s = windowShape(bars)
		for _, b := range bars {
			if len(b) > 0 {
				s.OldRefs++
			}
		}
	}
	count := s.OldRefs
	var done int64
	out := bars
	if !private {
		out = make(map[string][]md.Bar, len(bars))
	}
	for code, b := range bars {
		if len(b) == 0 {
			continue
		}
		if trace {
			if done == count/2 {
				replaymetrics.EmitWindow(ctx, "tailHalf", s)
			}
			if done == count-1 {
				replaymetrics.EmitWindow(ctx, "tailEnd", s)
			}
		}
		start := 0
		if lookback > 0 && lookback < len(b)-1 {
			start = len(b) - lookback - 1
			if replaydata.Filters(ctx) != nil {
				start = len(b)
				for live := 0; start > 0 && live < lookback; {
					start--
					if !b[start].Halted {
						live++
					}
				}
			}
		}
		if private {
			keep := make([]md.Bar, len(b)-start)
			copy(keep, b[start:])
			out[code] = keep
		} else {
			out[code] = append([]md.Bar(nil), b[start:]...)
		}
		if trace {
			aliases += retainedWindowRef(b[start:], out[code])
			if private {
				s.OldRefs--
				s.Rows -= int64(len(b))
				s.Capacity -= int64(cap(b))
			}
			done++
			n := int64(len(out[code]))
			s.Copied += n
			s.Allocations++
			s.Rows += n
			s.Capacity += int64(cap(out[code]))
		}
	}
	return out, aliases
}

// Compare the start of the source suffix while both slices are live. A
// three-index reslice can hide a retained array from capacity measurements.
func retainedWindowRef(previous, keep []md.Bar) int64 {
	if len(previous) > 0 && len(keep) > 0 && &previous[0] == &keep[0] {
		return 1
	}
	return 0
}
