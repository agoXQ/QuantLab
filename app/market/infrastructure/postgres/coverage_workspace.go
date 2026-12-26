package postgres

import (
	"context"
	"sync/atomic"

	"github.com/agoXQ/QuantLab/pkg/replaymetrics"
)

const (
	coverageGroupLimit   = 8 << 20
	coverageProcessLimit = 12 << 20
	// Includes the occupancy/length byte, delimiter and row contents.
	coverageSlot = 256
)

// Only the byte counter is shared. No data, buffers, or eligibility proof
// may survive this group's source scan.
var coverageInUse atomic.Int64

type coverageWorkspace struct {
	charge            int64
	first, days, size int
	data              []byte
	index             map[string]int
}

func coverageBudget(days, limit int) (int, int64) {
	if days <= 0 || days > coverageGroupLimit/coverageSlot || limit <= 0 {
		return 0, 0
	}
	// At least 512 KiB for a single stock's temporary packed string.
	// Another 512 KiB covers array alignment, 128 symbol lookups, the SQL
	// scan destinations and scratch. Never multiply unbounded date spans.
	fixed := (512 << 10) + max(512<<10, days*coveragePackedWidth)
	limit = min(limit, coverageGroupLimit)
	if fixed >= limit {
		return 0, 0
	}
	size := min(coverageBatchSize(days), (limit-fixed)/coverageSlot/days)
	if size == 0 {
		return 0, 0
	}
	return size, int64(fixed + size*days*coverageSlot)
}

func acquireCoverageWorkspace(ctx context.Context, first, days, limit int) *coverageWorkspace {
	size, charge := coverageBudget(days, limit)
	if size == 0 {
		return nil
	}
	for {
		held := coverageInUse.Load()
		if charge > coverageProcessLimit-held {
			return nil
		}
		if coverageInUse.CompareAndSwap(held, held+charge) {
			replaymetrics.Add(ctx, "source_raw_reserved", charge)
			replaymetrics.Max(ctx, "source_raw_process_peak", held+charge)
			break
		}
	}
	return &coverageWorkspace{charge: charge, first: first, days: days, size: size,
		data: make([]byte, size*days*coverageSlot), index: make(map[string]int, size)}
}

func (w *coverageWorkspace) release(ctx context.Context) {
	w.data = nil
	w.index = nil
	coverageInUse.Add(-w.charge)
	replaymetrics.Add(ctx, "source_raw_released", w.charge)
	w.charge = 0
}
