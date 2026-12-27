package backtest

import (
	"context"
	"fmt"
	"maps"
	"math"
	"math/rand"
	"slices"
	"strings"
	"testing"
	"time"

	job "github.com/agoXQ/QuantLab/app/backtest/domain/backtestjob"
	ex "github.com/agoXQ/QuantLab/app/backtest/domain/executor"
	md "github.com/agoXQ/QuantLab/app/backtest/domain/marketdata"
	"github.com/agoXQ/QuantLab/pkg/replaymetrics"
)

// Keep both a borrowed map and references to its original backing arrays.
// A caller observing this data after Execute must see the same input.
type windowBorrower struct {
	original, views map[string][]md.Bar
}

func (b *windowBorrower) Execute(_ context.Context, q ex.Request) (*ex.Result, error) {
	b.original, b.views = q.Bars, maps.Clone(q.Bars)
	return &ex.Result{}, nil
}

func checkWindowBars(t *testing.T, label string, want, got map[string][]md.Bar) {
	t.Helper()
	for _, code := range slices.Sorted(maps.Keys(want)) {
		x := want[code]
		y, ok := got[code]
		if !ok || (x == nil) != (y == nil) || len(x) != len(y) {
			t.Fatalf("%s %s: want %d rows (nil %t), got %d (nil %t, present %t)", label, code, len(x), x == nil, len(y), y == nil, ok)
		}
		for i := range x {
			if x[i] != y[i] {
				t.Fatalf("%s %s %s row %d: want %+v, got %+v", label, code, x[i].TradeDate.Format(time.DateOnly), i, x[i], y[i])
			}
		}
	}
	if len(want) != len(got) {
		t.Fatalf("%s: stock count %d, want %d", label, len(got), len(want))
	}
}

func TestReplayWindowExactCapacity(t *testing.T) {
	day := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
	for _, capacity := range []int{61, 121, 122} {
		earlier := make([]md.Bar, 61, capacity)
		earlier[60].TradeDate = day.AddDate(0, 0, -1)
		inputs := map[string][]md.Bar{"A": make([]md.Bar, 60)}
		for i := range inputs["A"] {
			inputs["A"][i].TradeDate = day.AddDate(0, 0, i)
		}
		ctx, c := replaymetrics.Observe(t.Context())
		idx, _, err := mergeReplayWindow(ctx, inputs, map[string][]md.Bar{"A": earlier}, true, replayWindowPolicy{exact: true})
		if err != nil || idx["A"][day] != 61 || len(inputs["A"]) != 121 || inputs["A"][60] != earlier[60] {
			t.Fatal(err, idx)
		}
		got := inputs["A"]
		if capacity == 61 {
			if cap(got) != 121 || c.Snapshot()["window_exact"] != 1 {
				t.Fatal("expected exact expansion", cap(got), c.Snapshot())
			}
		} else if &got[0] != &earlier[0] || c.Snapshot()["window_exact"] > 0 {
			t.Fatal("unused spare capacity")
		}
	}
}

func TestReplayWindowTemplate(t *testing.T) {
	day := time.Date(2025, 1, 3, 1, 30, 0, 0, time.FixedZone("fixture", 8*3600))
	rows := func(price int, offsets ...int) []md.Bar {
		bars := make([]md.Bar, len(offsets))
		for i, j := range offsets {
			bars[i] = md.Bar{TradeDate: day.AddDate(0, 0, j), Close: float64(price + i), Open: float64(price + i)}
		}
		return bars
	}
	for trial := range 20 {
		bars := map[string][]md.Bar{
			"A": rows(10, 0, 1, 3), "B": rows(20, 0, 1, 3),
			"C": rows(30, 0, 2, 3), "D": rows(40, 0, 1, 3),
			"E": rows(50, 0, 1, 1), "F": rows(60, 1, 0, 3),
			"G": rows(70, -1, 1, 3), "H": rows(80, 0, 1),
		}
		if trial%2 != 0 {
			bars["A"] = rows(10, 0, 0, 3)
		}
		ctx, c := replaymetrics.Observe(t.Context())
		history := map[string][]md.Bar{"D": rows(39, -1), "S": rows(1, -7)}
		got, _, err := mergeReplayWindow(ctx, bars, history, true, replayWindowPolicy{exact: true, share: true})
		if err != nil {
			t.Fatal(err)
		}
		if trial%2 != 0 {
			if c.Snapshot()["window_shares"] != 0 || got["A"][normalizeDate(day)] != 1 {
				t.Fatal("duplicate template accepted")
			}
			continue
		}
		if c.Snapshot()["window_shares"] != 1 || fmt.Sprintf("%p", got["A"]) != fmt.Sprintf("%p", got["B"]) {
			t.Fatal("expected only A and B to share their date table", c.Snapshot())
		}
		for _, code := range []string{"C", "D", "E", "F", "G", "H", "S"} {
			if fmt.Sprintf("%p", got[code]) == fmt.Sprintf("%p", got["A"]) {
				t.Fatal("invalid share", code)
			}
		}
		close := map[string]float64{}
		closesAt(got, bars, normalizeDate(day), close)
		if close["A"] != 10 || close["B"] != 20 || close["D"] != 40 || close["F"] != 61 || !math.IsNaN(close["S"]) || !math.IsNaN(close["G"]) {
			t.Fatal("bad lookup", close)
		}
		if got["E"][normalizeDate(day.AddDate(0, 0, 1))] != 2 {
			t.Fatal("wrong duplicate position")
		}
	}
}

func TestReplayWindowDenseIndexCounters(t *testing.T) {
	ctx, c := replaymetrics.Observe(t.Context())
	bars := make(map[string][]md.Bar, 5000)
	rows := make([]md.Bar, 60)
	for i := range 5000 {
		bars[fmt.Sprintf("%06d", i)] = rows
	}
	day := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
	var old map[time.Time]int
	for window := range 22 {
		for i := range rows {
			rows[i].TradeDate = day.AddDate(0, 0, 60*window+i)
		}
		idx, _, err := mergeReplayWindow(ctx, bars, nil, true, replayWindowPolicy{share: true})
		if err != nil {
			t.Fatal(err)
		}
		if window > 0 {
			if _, ok := old[rows[0].TradeDate]; ok {
				t.Fatal("rewrote the previous date table")
			}
		}
		old = idx["000000"]
	}
	if work := c.Snapshot(); work["window_shares"] != 109978 || work["window_index_built"] != 22*60 || work["window_index_verified"] != 109978*60 {
		t.Fatal(work)
	}
}

type failedShard struct{ leftDone chan struct{} }

func (p failedShard) Execute(_ context.Context, q ex.Request) (*ex.Result, error) {
	if q.Universe[0] == "000000" {
		close(p.leftDone)
		return &ex.Result{Signals: []ex.Signal{{StockCode: "000000"}}}, nil
	}
	return nil, fmt.Errorf("failed right shard")
}

func TestReplayWindowShardFailure(t *testing.T) {
	probe := failedShard{make(chan struct{})}
	s := &service{deps: Dependencies{Executor: probe}}
	j := &job.BacktestJob{Generation: 1, UserID: 1, FormulaProfile: "tdx_daily_v1"}
	j.Config.SnapshotFormat = 2
	j.Config.SnapshotID = "sha256:" + strings.Repeat("a", 64)
	for i := range 4096 {
		j.Universe = append(j.Universe, fmt.Sprintf("%06d", i))
	}
	scratch := map[string]any{}
	got, err := s.executeStrategy(t.Context(), j, "MA(CLOSE,5)>0", time.Date(2025, 1, 2, 0, 0, 0, 0, time.UTC), nil, scratch)
	if err == nil || !strings.Contains(err.Error(), "failed right shard") || got != nil || len(scratch) != 0 || s.signals.bytes != 0 {
		t.Fatal("incomplete shard published", got, err)
	}
	select {
	case <-probe.leftDone:
	default:
		t.Fatal("returned before joining the left shard")
	}
}

// Independent oracle: do not reuse the candidate's indexing or truncation
// functions, and use calendar components in the original location.
func TestReplayWindowReference(t *testing.T) {
	g := rand.New(rand.NewSource(31882))
	day := time.Date(2025, 1, 3, 1, 30, 0, 0, time.FixedZone("fixture", 8*3600))
	for sample := range 80 {
		current, previous := map[string][]md.Bar{}, map[string][]md.Bar{}
		lookback := []int{-1, 0, 1, 59, 60, 61, 80}[sample%7]
		for i := range 72 {
			code := fmt.Sprintf("s%02d", i)
			length := g.Intn(66)
			if i < 30 {
				length = 61
			}
			for j := -length; j < 0; j++ {
				previous[code] = append(previous[code], md.Bar{StockCode: code, TradeDate: day.AddDate(0, 0, j), Close: float64(i*1000 + j)})
			}
			if i%11 == 5 {
				continue
			}
			if i%9 == 8 {
				current[code] = nil
				continue
			}
			if i == 68 {
				current[code] = []md.Bar{}
				continue
			}
			for j := range 60 {
				d := j
				if i >= 30 {
					if g.Intn(11) == 2 {
						continue
					}
					if g.Intn(7) == 3 {
						d--
					}
					if g.Intn(5) == 2 {
						d = g.Intn(60)
					}
				}
				current[code] = append(current[code], md.Bar{StockCode: code, TradeDate: day.AddDate(0, 0, d), Close: float64(i*1000 + j)})
			}
		}
		for _, skip := range []bool{true, false} {
			label := fmt.Sprintf("case=%d skip=%v", sample, skip)
			in := maps.Clone(current)
			for code, rows := range in {
				in[code] = slices.Clone(rows)
			}
			history := maps.Clone(previous)
			want := maps.Clone(current)
			for code, rows := range want {
				want[code] = slices.Clone(rows)
			}
			for code, rows := range previous {
				history[code] = slices.Clone(rows)
				want[code] = append(slices.Clone(rows), current[code]...)
			}
			got, anyBars, err := mergeReplayWindow(t.Context(), in, history, skip, replayWindowPolicy{exact: skip, share: skip})
			if err != nil {
				t.Fatal(err)
			}
			if !anyBars || len(got) != len(want) || len(history) != 0 {
				t.Fatalf("%s: invalid coverage", label)
			}
			checkWindowBars(t, label, want, in)
			suffix := map[string][]md.Bar{}
			for _, code := range slices.Sorted(maps.Keys(want)) {
				all := want[code]
				first := 0
				if skip {
					first = len(previous[code])
				}
				oracle := map[time.Time]int{}
				for i := first; i < len(all); i++ {
					y, m, d := all[i].TradeDate.Date()
					oracle[time.Date(y, m, d, 0, 0, 0, 0, time.UTC)] = i
				}
				for _, date := range slices.SortedFunc(maps.Keys(oracle), time.Time.Compare) {
					if pos, ok := got[code][date]; !ok || pos != oracle[date] {
						t.Fatalf("%s %s %s: offset want %d, got %d (present %v)", label, code, date.Format(time.DateOnly), oracle[date], pos, ok)
					}
				}
				if got[code] == nil || len(got[code]) != len(oracle) {
					t.Fatalf("%s %s: missing map or unexpected dates", label, code)
				}
				if len(all) > 0 {
					if lookback > 0 && len(all) > lookback+1 {
						all = all[len(all)-lookback-1:]
					}
					suffix[code] = all
				}
			}
			var borrower windowBorrower
			if _, err := borrower.Execute(t.Context(), ex.Request{Bars: in}); err != nil {
				t.Fatal(err)
			}
			var kept map[string][]md.Bar
			if skip && lookback > 0 {
				kept, _ = copyWindowHistory(t.Context(), privateWindowHistory(history, in), lookback, true)
			} else {
				kept = retainReplayHistory(in, lookback)
			}
			checkWindowBars(t, "handoff map "+label, want, borrower.original)
			checkWindowBars(t, "handoff arrays "+label, want, borrower.views)
			// Mutate borrowed storage after handoff, including the latest day.
			for code, rows := range borrower.views {
				if len(rows) > 0 {
					rows[len(rows)-1].Close++
				}
				delete(borrower.original, code)
			}
			checkWindowBars(t, "retained "+label, suffix, kept)
		}
	}
}

func TestReplayWindowPrivateHistoryCapacity(t *testing.T) {
	rows := make([]md.Bar, 121)
	for i := range rows {
		rows[i].Close = float64(i + 1)
	}
	source := map[string][]md.Bar{}
	for i := range 5000 {
		source[fmt.Sprint(i)] = rows
	}
	private := privateWindowHistory(nil, source)
	ctx := replaymetrics.WithWindowSink(t.Context(), func(phase string, x replaymetrics.WindowStats) {
		if phase != "tailHalf" && phase != "tailEnd" {
			return
		}
		var refs int64
		for _, b := range private {
			if &b[0] == &rows[0] {
				refs++
			}
		}
		if refs != x.OldRefs {
			t.Fatalf("%s: actual original arrays %d, reported %d", phase, refs, x.OldRefs)
		}
	})
	kept, aliases := copyWindowHistory(ctx, private, 60, true)
	if aliases != 0 {
		t.Fatal("retained source arrays", aliases)
	}
	if s := windowShape(kept); s.Capacity != 305000 || s.Rows != s.Capacity || s.Stocks != 5000 {
		t.Fatal(s)
	}
	kept["1"][0].Close = 0
	if kept["0"][0].Close != 61 || rows[60].Close != 61 || len(source) != 5000 {
		t.Fatal("overlapping arrays")
	}
	for _, lookback := range []int{1, 59, 60, 61, 121, int(^uint(0) >> 1)} {
		src := map[string][]md.Bar{"X": rows, "suspended": rows[:1], "empty": nil}
		h, _ := copyWindowHistory(t.Context(), privateWindowHistory(nil, src), lookback, true)
		k := min(lookback, len(rows)-1) + 1
		if len(h) != 2 || len(h["X"]) != k || cap(h["X"]) != k || len(h["suspended"]) != 1 {
			t.Fatalf("lookback %d: %+v", lookback, windowShape(h))
		}
	}
}

func TestReplayWindowAliasMeter(t *testing.T) {
	b := make([]md.Bar, 121)
	if retainedWindowRef(b[60:], b[60:121:121]) != 1 || retainedWindowRef(b[60:], append([]md.Bar(nil), b[60:]...)) != 0 {
		t.Fatal("clipped tail still aliases the window")
	}
}
