package frozen

import (
	"bytes"
	"compress/zlib"
	"context"
	"crypto/sha256"
	"database/sql"
	"database/sql/driver"
	"encoding/gob"
	"errors"
	"fmt"
	"io"
	"reflect"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	m "github.com/agoXQ/QuantLab/app/backtest/domain/marketdata"
	"github.com/agoXQ/QuantLab/pkg/replaymetrics"
)

// Keep cursor behavior and real block verification in these unit tests. The
// isolated driver only substitutes the bytea source, never the reader.
type segmentSource map[string][]byte

func (s segmentSource) Driver() driver.Driver                        { return nil }
func (s segmentSource) Connect(context.Context) (driver.Conn, error) { return s, nil }
func (s segmentSource) Begin() (driver.Tx, error)                    { return nil, driver.ErrSkip }
func (s segmentSource) Close() error                                 { return nil }
func (s segmentSource) Prepare(string) (driver.Stmt, error)          { return nil, driver.ErrSkip }
func (s segmentSource) QueryContext(_ context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	if len(args) != 1 {
		return nil, errors.New("unexpected query")
	}
	data := s[args[0].Value.(string)]
	if data != nil && strings.Contains(query, "sha256(") {
		h := sha256.Sum256(data)
		data = h[:]
	}
	return &segmentRows{data}, nil
}

type segmentRows struct{ data []byte }

func (*segmentRows) Columns() []string { return []string{"payload"} }
func (*segmentRows) Close() error      { return nil }
func (s *segmentRows) Next(dst []driver.Value) error {
	if s.data == nil {
		return io.EOF
	}
	dst[0] = s.data
	s.data = nil
	return nil
}

func segmentBars(code string, start, n int) []m.Bar {
	vals := make([]m.Bar, n)
	for i := range vals {
		vals[i] = m.Bar{StockCode: code, TradeDate: fixtureDay(start + i), Close: float64(start+i) + .5, Amount: float64(i) * 3.125}
	}
	return vals
}
func segmentBlock(t *testing.T, groups ...[]m.Bar) []byte {
	t.Helper()
	var buf bytes.Buffer
	z := zlib.NewWriter(&buf)
	enc := gob.NewEncoder(z)
	for _, g := range groups {
		if err := enc.Encode(g); err != nil {
			t.Fatal(err)
		}
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}
func segmentFixture(t *testing.T, lengths ...int) (*reader, segmentSource, m.BarsRequest) {
	t.Helper()
	db := segmentSource{}
	src := sql.OpenDB(db)
	t.Cleanup(func() { src.Close() })
	q := windowRequest(0, 0)
	r := &reader{source: src, version: q.DataVersion, universe: poolIdentity(q.StockCodes)}
	r.window.budget = &windowBudget{limit: 12 << 20}
	r.hashing.state.Store(1)
	start := 0
	for _, n := range lengths {
		rows := segmentBars("a", start, n)
		for _, b := range rows {
			r.Days = append(r.Days, b.TradeDate)
		}
		raw := segmentBlock(t, rows)
		id := digest(raw)
		db[id] = raw
		r.Parts = append(r.Parts, part{Start: fixtureDay(start), End: fixtureDay(start + n - 1), Digest: id})
		start += n
	}
	q.Range.End = fixtureDay(start - 1)
	return r, db, q
}

func TestDecodeMovement(t *testing.T) {
	r, _, q := segmentFixture(t, 10, 22, 22, 6)
	ctx, c := replaymetrics.Observe(t.Context())
	// No BeginWindowReuse means no spare capacity. The old prefix is
	// transferred in full at every growth, independently of new rows.
	got, err := r.LoadBars(ctx, q)
	if err != nil || len(got["a"]) != 60 || got["none"] != nil {
		t.Fatal(err, got)
	}
	v := c.Snapshot()
	if v["decode_moved_rows"] != 96 || v["decode_materialized_rows"] != 60 || v["decode_allocations"] != 4 || v["decode_segment_windows"] != 0 || v["decoded"] != 60 || v["used"] != 60 {
		t.Fatalf("prefix copies must be 10 + 32 + 54, with 60 new rows, got %v", v)
	}
}
func TestFrozenReplayWindowCapability(t *testing.T) {
	if _, ok := any(&reader{}).(interface{ FrozenReplayWindow() }); !ok {
		t.Fatal("format 2 reader lacks window capability")
	}
}

func TestDecodeStats(t *testing.T) {
	r, _, q := segmentFixture(t, 1, 2, 3, 4)
	var records []replaymetrics.WindowStats
	var phase []string
	ctx := replaymetrics.WithWindowSink(t.Context(), func(p string, stats replaymetrics.WindowStats) {
		phase = append(phase, p)
		records = append(records, stats)
	})
	if _, err := r.LoadBars(ctx, q); err != nil {
		t.Fatal(err)
	}
	q.DataVersion = "bad"
	if _, err := r.LoadBars(ctx, q); !errors.Is(err, changed) {
		t.Fatal(err)
	}
	if len(records) != 2 || phase[0] != "decode" || phase[1] != "decodeError" {
		t.Fatal("missing window boundaries", phase)
	}
	s := records[0]
	if s.Parts != 4 || s.FromDay != 20250101 || s.ToDay != 20250110 || s.Stocks != 3 || s.Rows != 10 || s.Capacity != 10 || s.Allocations != 4 || s.Materialized != 10 || s.Moved != 10 || records[1].Rows != 0 {
		t.Fatal(records)
	}
}

func TestSegmentAdmission(t *testing.T) {
	for _, tc := range []struct {
		name  string
		parts int
		want  bool
	}{
		{"empty", 0, false}, {"one", 1, false}, {"two", 2, false}, {"three", 3, true}, {"four", 4, true}, {"warmup", 5, false},
		{"short", 3, false}, {"exact", 3, true}, {"busy", 3, false}, {"notOwner", 3, false}, {"duplicate", 3, false},
		{"pool", 3, false}, {"disabled", 4, false}, {"slow", 3, false}, {"reordered", 4, true}, {"subset", 3, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r, _, q := segmentFixture(t, 1, 1, 1, 1, 1)
			q.Range.Start = fixtureDay(1)
			q.Range.End = fixtureDay(tc.parts)
			if tc.name == "warmup" {
				q.Range.Start = fixtureDay(0)
			}
			if tc.name == "subset" {
				q.Range.Start = fixtureDay(2)
				q.Range.End = fixtureDay(4)
			}
			var s replaymetrics.WindowStats
			ctx, c := replaymetrics.Observe(t.Context())
			ctx = replaymetrics.WithWindowSink(ctx, func(_ string, stats replaymetrics.WindowStats) { s = stats })
			if tc.name != "notOwner" {
				defer r.BeginWindowReuse()()
			}
			switch tc.name {
			case "short":
				r.window.budget.limit = 8191
			case "exact":
				r.window.budget.limit = 8192
			case "duplicate":
				q.StockCodes = []string{"a", "b", "a"}
				r.universe = poolIdentity(q.StockCodes)
			case "pool":
				q.StockCodes = []string{"a"}
			case "reordered":
				q.StockCodes = []string{"none", "b", "a"}
				r.universe = poolIdentity(q.StockCodes)
			case "disabled":
				ctx = replaymetrics.Without(ctx, "segments")
			case "slow":
				ctx = replaymetrics.Without(ctx, "decode")
			case "busy":
				r.window.mu.Lock()
			}
			// No future tail should affect this test's reservation check.
			r.Days = nil
			pool := slices.Clone(q.StockCodes)
			got, err := r.LoadBars(ctx, q)
			if tc.name == "busy" {
				r.window.mu.Unlock()
			}
			if err != nil || len(got["a"]) != tc.parts || !slices.Equal(q.StockCodes, pool) {
				t.Fatal("incorrect input/rows", got, err)
			}
			charge := r.window.budget.used.Load()
			if s.Parts != int64(tc.parts) || (s.Slots != 0) != tc.want || (charge != 0) != tc.want || charge != s.Reserved || tc.want && (charge != 8192 || s.Slots != int64(len(pool))) {
				t.Errorf("window admission want %v, charge %d, stats %+v", tc.want, charge, s)
			}
			r.EndWindow()
			if r.window.budget.used.Load() != 0 || c.Snapshot()["cache_live_bytes"] != 0 {
				t.Fatal("leaked reservation")
			}
		})
	}
}

func TestSegmentCharge(t *testing.T) {
	if cost := segmentCharge(5000); cost < 5000*64 || cost > spareLimit || cost%8192 != 0 {
		t.Fatal("invalid slot reservation", cost)
	}
	for _, n := range []int{-1, 0, spareLimit, int(^uint(0) >> 1)} {
		if segmentCharge(n) != 0 {
			t.Fatal("oversized slot set", n)
		}
	}
}

func TestSegmentMerge(t *testing.T) {
	r, _, q := segmentFixture(t, 10, 22, 22, 6)
	ctx, c := replaymetrics.Observe(t.Context())
	defer r.BeginWindowReuse()()
	got, err := r.LoadBars(ctx, q)
	v := c.Snapshot()
	if err != nil || !slices.Equal(got["a"], segmentBarsJoined(10, 22, 22, 6)) || got["b"] != nil || got["none"] != nil || cap(got["a"]) != 60 {
		t.Fatal("wrong merged rows", err)
	}
	if v["load_reads"] != 4 || v["decodes"] != 4 || v["decoded"] != 60 || v["used"] != 60 ||
		v["decode_moved_rows"] != 54 || v["decode_materialized_rows"] != 60 || v["decode_allocations"] != 4 ||
		v["decode_buffered_rows"] != 44 || v["decode_copied_rows"] != 60 || v["decode_segment_windows"] != 1 ||
		v["cache_spare_peak_bytes"] != 8192 {
		t.Fatal("expected a single final copy after 54 prefix rows", v)
	}
	r.EndWindow()
	if r.window.budget.used.Load() != 0 {
		t.Fatal("reservation outlived its window")
	}
}
func segmentBarsJoined(lengths ...int) []m.Bar {
	var want []m.Bar
	for _, n := range lengths {
		want = append(want, segmentBars("a", len(want), n)...)
	}
	return want
}
func replaceSegmentBlock(r *reader, db segmentSource, i int, data []byte) {
	id := digest(data)
	db[id] = data
	r.Parts[i].Digest = id
}
func TestSegmentSparseAndScratch(t *testing.T) {
	r, db, q := segmentFixture(t, 4, 70, 3, 8)
	// A sparse stock has no first or final group. Another appears only once.
	// Dirty one group and check gob's omitted fields in subsequent zero rows.
	a := segmentBars("a", 4, 70)
	a[0].Halted, a[0].Industry, a[0].Volume = true, "energy", 400
	replaceSegmentBlock(r, db, 0, segmentBlock(t, segmentBars("a", 0, 4), nil, segmentBars("none", 0, 1)))
	replaceSegmentBlock(r, db, 1, segmentBlock(t, a, segmentBars("b", 5, 66)))
	replaceSegmentBlock(r, db, 2, segmentBlock(t, segmentBars("a", 74, 3), segmentBars("b", 74, 2)))
	q.Range.Start = fixtureDay(2)
	q.Range.End = fixtureDay(79)
	old, err := r.LoadBars(replaymetrics.Without(t.Context(), "decode"), q)
	if err != nil {
		t.Fatal(err)
	}
	ctx, c := replaymetrics.Observe(t.Context())
	defer r.BeginWindowReuse()()
	got, err := r.LoadBars(ctx, q)
	if err != nil || !reflect.DeepEqual(old, got) || len(got["b"]) != 68 || got["none"] != nil ||
		c.Snapshot()["decode_segment_windows"] != 1 {
		t.Fatal("clipped groups differ", err, c.Snapshot())
	}
	r.EndWindow()
	// A single segment at the beginning must not trigger a duplicate copy.
	q.Range.Start = fixtureDay(0)
	next, err := r.LoadBars(ctx, q)
	if err != nil || len(next["none"]) != 1 || next["none"][0].Close != .5 || !slices.Equal(next["b"], got["b"]) {
		t.Fatal(err)
	}
	clear(next["b"])
	if !slices.Equal(old["b"], got["b"]) {
		t.Fatal("retained a writable input")
	}
}

func TestSegmentCarryAndFallback(t *testing.T) {
	for _, mode := range []string{"crossPage", "split", "mixed", "reverse", "disabled", "changed"} {
		t.Run(mode, func(t *testing.T) {
			r, db, q := segmentFixture(t, pageRows+4, 1, 1)
			var input []m.Bar
			switch mode {
			case "split":
				input = []m.Bar{{StockCode: "a", TradeDate: fixtureDay(1), Close: 32},
					{StockCode: "b", TradeDate: fixtureDay(2), Close: 11},
					{StockCode: "a", TradeDate: fixtureDay(1), Close: 33}}
			case "mixed":
				input = []m.Bar{{StockCode: "a", TradeDate: fixtureDay(1), Close: 32},
					{StockCode: "b", TradeDate: fixtureDay(2), Close: 11},
					{StockCode: "a", TradeDate: fixtureDay(1), Close: 33}}
			case "reverse":
				input = []m.Bar{{StockCode: "a", TradeDate: fixtureDay(4), Close: 32},
					{StockCode: "a", TradeDate: fixtureDay(3), Close: 33}}
			}
			if input != nil {
				data := segmentBlock(t, input)
				if mode == "split" {
					data = segmentBlock(t, input[:1], input[1:2], input[2:])
				}
				replaceSegmentBlock(r, db, 0, data)
			}
			q.Range.Start = fixtureDay(1)
			old, err := r.LoadBars(replaymetrics.Without(t.Context(), "decode"), q)
			if err != nil {
				t.Fatal(err)
			}
			ctx, c := replaymetrics.Observe(t.Context())
			if mode == "disabled" {
				ctx = replaymetrics.Without(ctx, "segments")
			}
			defer r.BeginWindowReuse()()
			if _, err = r.LoadBars(ctx, windowRequest(0, 0)); err != nil {
				t.Fatal(err)
			}
			r.EndWindow()
			if mode == "changed" {
				db[r.Parts[0].Digest] = []byte("corrupt")
			}
			got, err := r.LoadBars(ctx, q)
			r.EndWindow()
			v := c.Snapshot()
			if r.window.budget.used.Load() != 0 || v["cache_live_bytes"] != 0 {
				t.Fatal("leaked", v)
			}
			if mode == "changed" {
				if !errors.Is(err, corrupt) || got != nil || v["hit_reads"] != 1 || v["carry_hits"] != 0 {
					t.Fatal("revalidation", err, v)
				}
				return
			}
			if err != nil || !reflect.DeepEqual(old, got) || v["carry_hits"] != 1 || v["hit_reads"] != 1 || v["digest_reads"] != 1 || v["decodes"] != 3 || v["used"] != v["decode_materialized_rows"] {
				t.Fatal("carry must preserve all stock rows and reverify exactly once", err, v)
			}
			switch mode {
			case "crossPage":
				if v["decode_moved_rows"] != pageRows+4 || v["decode_allocations"] != 4 || v["decode_segment_windows"] != 1 {
					t.Fatal("a page boundary split one group", v)
				}
			case "disabled":
				if v["decode_segment_admissions"] != 0 || v["decode_segment_disabled"] != 2 {
					t.Fatal(v)
				}
			default:
				if v["decode_segment_fallbacks"] != 1 || v["decode_segment_windows"] != 0 {
					t.Fatal("did not detect repeated tail group", v)
				}
			}
		})
	}
}

func TestSegmentDirectFallback(t *testing.T) {
	for _, mode := range []string{"split", "mixed", "reverse"} {
		t.Run(mode, func(t *testing.T) {
			r, db, q := segmentFixture(t, 2, 2, 2, 2)
			a, b := segmentBars("a", 4, 2), segmentBars("b", 4, 2)
			var data []byte
			switch mode {
			case "split":
				a[1].TradeDate = a[0].TradeDate
				data = segmentBlock(t, a[:1], b, a[1:])
			case "mixed":
				data = segmentBlock(t, append(a[:1:1], b...), a[1:])
			case "reverse":
				data = segmentBlock(t, []m.Bar{a[1], a[0]}, b)
			}
			replaceSegmentBlock(r, db, 2, data)
			old, err := r.LoadBars(replaymetrics.Without(t.Context(), "decode"), q)
			if err != nil {
				t.Fatal(err)
			}
			ctx, c := replaymetrics.Observe(t.Context())
			defer r.BeginWindowReuse()()
			got, err := r.LoadBars(ctx, q)
			v := c.Snapshot()
			if err != nil || !reflect.DeepEqual(old, got) || v["decode_segment_fallbacks"] != 1 || v["decodes"] != 4 || v["used"] != 10 || v["decode_materialized_rows"] != 10 || v["decode_segment_windows"] != 0 {
				t.Fatal("replayed or lost a segment", err, v)
			}
		})
	}
}

// Interrupt work after all compressed blocks have been consumed. The
// first check at that boundary passes; a later check must abort the flush.
type cancelDuringDrain struct {
	context.Context
	counter *replaymetrics.Counter
	cancel  context.CancelFunc
	checks  atomic.Int32
}

func (c *cancelDuringDrain) Err() error {
	if c.counter.Snapshot()["decodes"] == 4 && c.checks.Add(1) == 2 {
		c.cancel()
	}
	return c.Context.Err()
}

func TestSegmentFailures(t *testing.T) {
	for _, mode := range []string{"missing", "digest", "checksum", "cancelBeforeEOF", "cancelDuringDrain"} {
		t.Run(mode, func(t *testing.T) {
			r, db, q := segmentFixture(t, 4, 4, 4, 4)
			q.Range.End = fixtureDay(14)
			// b has no last group, so a complete window needs to drain it.
			for i := range 3 {
				replaceSegmentBlock(r, db, i, segmentBlock(t, segmentBars("a", 4*i, 4), segmentBars("b", 4*i, 4)))
			}
			ctx, c := replaymetrics.Observe(t.Context())
			var phase string
			ctx = replaymetrics.WithWindowSink(ctx, func(p string, s replaymetrics.WindowStats) {
				phase = p
				if p == "decodeError" && (s.Rows != 0 || s.Capacity != 0 || s.Slots == 0) {
					t.Fatalf("bad failure marker %+v", s)
				}
			})
			parent, cancel := context.WithCancel(ctx)
			defer cancel()
			failCtx := parent
			done := r.BeginWindowReuse()
			defer done()
			second, last := r.Parts[1].Digest, r.Parts[3].Digest
			saved := db[second]
			want := corrupt
			switch mode {
			case "missing":
				delete(db, second)
				want = missing
			case "digest":
				db[second] = []byte("different")
			case "checksum":
				bad := slices.Clone(db[last])
				bad[len(bad)-1] ^= 1
				replaceSegmentBlock(r, db, 3, bad)
			case "cancelBeforeEOF":
				failCtx = cancelAfterPage{parent, r.window.budget, cancel}
				want = context.Canceled
			case "cancelDuringDrain":
				failCtx = &cancelDuringDrain{Context: parent, counter: c, cancel: cancel}
				want = context.Canceled
			}
			got, err := r.LoadBars(failCtx, q)
			v := c.Snapshot()
			if got != nil || !errors.Is(err, want) || v["cache_live_bytes"] != 0 || r.window.budget.used.Load() != 0 || r.window.tail.first != nil || phase != "decodeError" || v["decode_segment_windows"] != 0 {
				t.Fatalf("partial output=%v err=%v phase=%q stats=%v", got != nil, err, phase, v)
			}
			if strings.HasPrefix(mode, "cancel") && v["cache_peak_bytes"] < pageBytes {
				t.Fatal("canceled without an active tail")
			}
			done()
			done()
			db[second] = saved
			r.Parts[3].Digest = last
			retry := r.BeginWindowReuse()
			again, err := r.LoadBars(ctx, q)
			r.EndWindow()
			retry()
			if err != nil || len(again["a"]) != 15 || len(again["b"]) != 12 || c.Snapshot()["carry_hits"] != 0 || r.window.budget.used.Load() != 0 {
				t.Fatal("failed retry", err, c.Snapshot())
			}
		})
	}
}

type badClose struct{ io.Reader }

func (badClose) Close() error { return io.ErrClosedPipe }

func TestSegmentStreamClose(t *testing.T) {
	var buf bytes.Buffer
	if err := gob.NewEncoder(&buf).Encode(segmentBars("a", 0, 1)); err != nil {
		t.Fatal(err)
	}
	out := blockOutput{q: windowRequest(0, 1), bars: map[string][]m.Bar{"a": nil}, fast: true}
	err := out.decodeStream(t.Context(), badClose{&buf})
	if !errors.Is(err, corrupt) || len(out.bars["a"]) != 1 {
		t.Fatalf("must reject stream after decoding on failed close: %v", err)
	}
	ctx, stop := context.WithCancel(t.Context())
	stop()
	if err = out.decodeStream(ctx, badClose{&buf}); !errors.Is(err, context.Canceled) {
		t.Fatal("close masked cancellation", err)
	}
}

// Hold the first payload read after admission. Other readers can still
// make progress, but cannot reuse or prematurely release its reservation.
type pauseSegmentSource struct {
	snapshotSource
	once   atomic.Bool
	ready  chan struct{}
	resume chan struct{}
}

func (s *pauseSegmentSource) QueryRowContext(ctx context.Context, sqlText string, args ...any) *sql.Row {
	if s.once.CompareAndSwap(false, true) {
		close(s.ready)
		select {
		case <-s.resume:
		case <-ctx.Done():
		}
	}
	return s.snapshotSource.QueryRowContext(ctx, sqlText, args...)
}

func TestSegmentConcurrentBudget(t *testing.T) {
	ctx, stop := context.WithTimeout(t.Context(), 10*time.Second)
	defer stop()
	first, _, q := segmentFixture(t, 2, 2, 2)
	second, _, _ := segmentFixture(t, 2, 2, 2)
	budget := &windowBudget{limit: segmentCharge(len(q.StockCodes))}
	first.window.budget = budget
	second.window.budget = budget
	pause := &pauseSegmentSource{snapshotSource: first.source, ready: make(chan struct{}), resume: make(chan struct{})}
	first.source = pause
	done := first.BeginWindowReuse()
	defer done()
	defer second.BeginWindowReuse()()
	active, c1 := replaymetrics.Observe(ctx)
	active, cancel := context.WithCancel(active)
	defer cancel()
	ended := make(chan error, 1)
	go func() {
		rows, err := first.LoadBars(active, q)
		if rows != nil {
			err = errors.New("canceled owner published partial data")
		}
		ended <- err
	}()
	select {
	case <-pause.ready:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	case err := <-ended:
		t.Fatal("failed before barrier", err)
	}
	if budget.used.Load() != budget.limit {
		t.Fatal("owner did not charge slots")
	}
	other, c2 := replaymetrics.Observe(ctx)
	for _, reader := range []*reader{first, second} {
		rows, err := reader.LoadBars(other, q)
		if err != nil || len(rows["a"]) != 6 {
			t.Fatal("blocked or incomplete fallback", err)
		}
	}
	second.EndWindow()
	v := c2.Snapshot()
	if budget.used.Load() != budget.limit || v["decode_segment_windows"] != 0 || v["decode_segment_budget"] != 1 || v["decode_segment_no_owner"] != 1 || v["cache_live_bytes"] != 0 {
		t.Errorf("overlap cut through shared limit: %v, charged=%d", v, budget.used.Load())
	}
	cancel()
	if err := <-ended; !errors.Is(err, context.Canceled) {
		t.Fatal("cancel", err)
	}
	done()
	if c1.Snapshot()["cache_live_bytes"] != 0 || budget.used.Load() != 0 {
		t.Fatal("reservation leaked")
	}
	if rows, err := second.LoadBars(other, q); err != nil || len(rows["a"]) != 6 {
		t.Fatal("retry", err)
	}
	second.EndWindow()
	if c2.Snapshot()["decode_segment_windows"] != 1 || budget.used.Load() != 0 {
		t.Fatal("no budget on retry", c2.Snapshot())
	}
}

// A malformed group can send thousands of stocks through the per-row
// fallback after we have already paid for an exact prefix. Growth must
// never silently turn one more quote into a second full window.
func TestSegmentMixedSpare(t *testing.T) {
	for _, budget := range []int64{0, spareLimit} {
		w := &windowState{budget: &windowBudget{limit: budget}}
		o := blockOutput{window: w, fast: true, bars: map[string][]m.Bar{}, q: windowRequest(0, 59)}
		mixed := make([]m.Bar, 5000)
		for i := range mixed {
			code := fmt.Sprintf("%06d", i+1)
			mixed[i] = m.Bar{StockCode: code, TradeDate: fixtureDay(22)}
			o.bars[code] = make([]m.Bar, 22)
		}
		n, err := o.consume(t.Context(), mixed)
		if err != nil || n != len(mixed) {
			t.Fatalf("used %d: %v", n, err)
		}
		var extra int64
		for _, rows := range o.bars {
			if len(rows) != 23 {
				t.Fatal("lost quote")
			}
			extra += int64(cap(rows)-len(rows)) * barBytes
		}
		if extra > w.spare || w.spare > budget {
			t.Fatalf("%d unplanned bytes, reserved=%d, budget=%d", extra, w.spare, budget)
		}
		w.releaseSpare()
		if w.budget.used.Load() != 0 {
			t.Fatal("charge leaked")
		}
	}
}

func TestSegmentDecodeCounters(t *testing.T) {
	r, _, q := segmentFixture(t, 4, 4, 4, 4)
	ctx, c := replaymetrics.Observe(t.Context())
	var windows []replaymetrics.WindowStats
	ctx = replaymetrics.WithWindowSink(ctx, func(p string, s replaymetrics.WindowStats) {
		if p == "decode" {
			windows = append(windows, s)
		}
	})
	defer r.BeginWindowReuse()()
	for _, d := range [][2]int{{0, 9}, {10, 15}} {
		q.Range.Start, q.Range.End = fixtureDay(d[0]), fixtureDay(d[1])
		if _, err := r.LoadBars(ctx, q); err != nil {
			t.Fatal(err)
		}
		r.EndWindow()
	}
	v := c.Snapshot()
	if len(windows) != 2 || windows[0].Decoded != 12 || windows[1].Decoded != 4 || windows[1].CarryHits != 1 || windows[0].Decoded+windows[1].Decoded != v["decoded"] || windows[0].CarryHits+windows[1].CarryHits != v["carry_hits"] {
		t.Fatal("window events disagree with request", windows, v)
	}
}
