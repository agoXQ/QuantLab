package frozen

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"

	m "github.com/agoXQ/QuantLab/app/backtest/domain/marketdata"
	"github.com/agoXQ/QuantLab/pkg/replaymetrics"
)

const (
	readerLimit = 8 << 20
	spareLimit  = 2 << 20
	pageRows    = 256
	barBytes    = int64(unsafe.Sizeof(m.Bar{}))
	// Account for heap page rounding, including the link and length.
	pageBytes = (int64(unsafe.Sizeof(tailPage{})) + 8191) &^ 8191
)

// No market data is shared. Only the optional byte allowance is global.
var processWindows = windowBudget{limit: 12 << 20}

type windowBudget struct {
	limit int64
	used  atomic.Int64
}

func (b *windowBudget) acquire(n int64) (int64, bool) {
	for {
		used := b.used.Load()
		if n <= 0 || n > b.limit-used {
			return used, false
		}
		if b.used.CompareAndSwap(used, used+n) {
			return used + n, true
		}
	}
}

type tailPage struct {
	next *tailPage
	size int
	rows [pageRows]m.Bar
}

type savedTail struct {
	index       int
	digest      string
	end         time.Time
	codes       []string
	first, last *tailPage
	stringRoom  int64
}

type windowState struct {
	mu          sync.Mutex
	enabled     bool
	budget      *windowBudget
	tail        savedTail
	held, spare int64
	// The observer belongs to the attempt, never to another reader.
	observer context.Context
}

// BeginWindowReuse is opt-in. Ordinary Provider callers own no lasting state.
func (r *reader) BeginWindowReuse() func() {
	w := &r.window
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.enabled {
		return func() {}
	}
	if w.budget == nil {
		w.budget = &processWindows
	}
	w.enabled = true
	return sync.OnceFunc(func() {
		w.mu.Lock()
		defer w.mu.Unlock()
		w.dropTail()
		w.releaseSpare()
		w.observer = nil
		w.enabled = false
	})
}

func (r *reader) EndWindow() {
	w := &r.window
	w.mu.Lock()
	defer w.mu.Unlock()
	w.releaseSpare()
}

func (w *windowState) releaseSpare() {
	if w.spare != 0 {
		w.budget.used.Add(-w.spare)
		replaymetrics.Add(w.observer, "cache_live_bytes", -w.spare)
		w.spare = 0
	}
}

func (w *windowState) dropTail() {
	w.tail = savedTail{}
	if w.held != 0 {
		w.budget.used.Add(-w.held)
		replaymetrics.Add(w.observer, "cache_live_bytes", -w.held)
		w.held = 0
	}
}

func (w *windowState) reserve(n int64) bool {
	if n <= 0 || n > readerLimit-w.held {
		return false
	}
	live, ok := w.budget.acquire(n)
	if !ok {
		return false
	}
	w.held += n
	replaymetrics.Add(w.observer, "cache_live_bytes", n)
	replaymetrics.Max(w.observer, "cache_peak_bytes", w.held)
	replaymetrics.Max(w.observer, "cache_process_peak_bytes", live)
	return true
}

func (w *windowState) begin(ctx context.Context) {
	if w.observer == nil && replaymetrics.Enabled(ctx) {
		w.observer = ctx
		replaymetrics.Add(ctx, "cache_live_bytes", 0)
		replaymetrics.Max(ctx, "cache_peak_bytes", 0)
		replaymetrics.Max(ctx, "cache_process_peak_bytes", 0)
		replaymetrics.Add(ctx, "carry_hits", 0)
	}
}

// Clone the pool once and only retain exact, ordered requests. Reject
// unusually large strings rather than retaining their backing storage.
func (w *windowState) startTail(i int, p part, q m.BarsRequest) bool {
	if len(q.StockCodes) > readerLimit/16 {
		return false
	}
	cost := int64(len(q.StockCodes))*16 + 8192
	for _, s := range q.StockCodes {
		if len(s) > 256 {
			return false
		}
		cost += int64(len(s)+31) &^ 15
	}
	if !w.reserve(cost) {
		return false
	}
	w.tail = savedTail{index: i, digest: p.Digest, end: q.Range.End, codes: make([]string, len(q.StockCodes))}
	for k, s := range q.StockCodes {
		w.tail.codes[k] = strings.Clone(s)
	}
	return true
}

func (w *windowState) save(b m.Bar) bool {
	t := &w.tail
	if t.last == nil || t.last.size == pageRows {
		if !w.reserve(pageBytes) {
			return false
		}
		page := new(tailPage)
		if t.last == nil {
			t.first = page
		} else {
			t.last.next = page
		}
		t.last = page
	}
	if len(b.StockCode) > 256 || len(b.Industry) > 256 {
		return false
	}
	// gob decoded strings already own their storage. Charge rounded
	// lengths in batches to avoid an atomic operation per observation.
	cost := int64((len(b.StockCode)+31)&^15 + (len(b.Industry)+31)&^15)
	if t.stringRoom < cost {
		if !w.reserve(8192) {
			return false
		}
		t.stringRoom += 8192
	}
	t.stringRoom -= cost
	t.last.rows[t.last.size] = b
	t.last.size++
	return true
}

func (t *savedTail) matches(i int, p part, q m.BarsRequest) bool {
	return t.first != nil && i == t.index && p.Digest == t.digest &&
		q.Range.Start.Equal(t.end.AddDate(0, 0, 1)) && !q.Range.End.Before(p.End) &&
		slices.Equal(t.codes, q.StockCodes)
}

func (w *windowState) reserveSpare(n int64) bool {
	if n <= 0 || n > spareLimit-w.spare {
		return false
	}
	live, ok := w.budget.acquire(n)
	if !ok {
		return false
	}
	w.spare += n
	replaymetrics.Add(w.observer, "cache_live_bytes", n)
	replaymetrics.Max(w.observer, "cache_process_peak_bytes", live)
	replaymetrics.Max(w.observer, "cache_spare_peak_bytes", w.spare)
	return true
}

// Skip a speculative allocation when even a dense, short-code estimate
// would exceed the per-reader allowance. Calendar gaps or an inaccurate
// estimate cannot affect correctness: save still enforces the byte cap.
func (r *reader) tailFits(p part, q m.BarsRequest) bool {
	remaining := readerLimit / (barBytes + 32)
	for _, day := range r.Days {
		if day.After(q.Range.End) && !day.After(p.End) {
			remaining -= int64(len(q.StockCodes))
			if remaining < 0 {
				return false
			}
		}
	}
	return true
}

// Bind eligibility to the verified pool without retaining mutable job or
// request slices. Each saved tail also owns a charged copy for exact comparison.
func poolIdentity(codes []string) (id [sha256.Size]byte) {
	h := sha256.New()
	var size [8]byte
	for _, code := range codes {
		binary.LittleEndian.PutUint64(size[:], uint64(len(code)))
		h.Write(size[:])
		h.Write([]byte(code))
	}
	h.Sum(id[:0])
	return id
}
