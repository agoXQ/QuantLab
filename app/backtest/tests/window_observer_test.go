package tests

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	app "github.com/agoXQ/QuantLab/app/backtest/application/backtest"
	j "github.com/agoXQ/QuantLab/app/backtest/domain/backtestjob"
	md "github.com/agoXQ/QuantLab/app/backtest/domain/marketdata"
	vo "github.com/agoXQ/QuantLab/app/backtest/domain/valueobject"
	"github.com/agoXQ/QuantLab/pkg/replaymetrics"
)

type frozenWindowProbe struct{ *windowProbe }

func (*frozenWindowProbe) FrozenReplayWindow() {}

func configureFrozenReplay(f *fixture, provider md.Provider) {
	f.deps.Jobs = localClaims{f.deps.Jobs, "sha256:" + strings.Repeat("a", 64), "2024-01-01"}
	f.deps.VerifyCoverage = func(context.Context, *j.BacktestJob) error { return nil }
	f.deps.OpenFrozen = func(context.Context, *j.BacktestJob) (md.Provider, error) { return provider, nil }
}

type windowObservations struct {
	phases []string
	events map[string][]replaymetrics.WindowStats
	work   map[string]int64
}

func runWindowObservation(t *testing.T, fail int, without ...string) windowObservations {
	t.Helper()
	f := newFixture(t)
	days := daily(time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC), 121)
	f.provider.SetCalendar(days)
	codes := []string{"A", "B", "C", "D"}
	for k, code := range codes {
		f.provider.SetBars(code, linearBars(days, float64(10+k), .01))
	}
	p := &frozenWindowProbe{&windowProbe{Provider: f.provider, failLoad: fail}}
	configureFrozenReplay(f, p)
	svc := app.NewService(f.deps)
	job, err := svc.Create(t.Context(), app.CreateBacktestRequest{UserID: 1, Formula: "CLOSE>0", FormulaProfile: "tdx_daily_v1", Universe: codes, InitialCapital: 1e6, Range: vo.DateRange{Start: days[0], End: days[120]}, Config: j.Config{LookbackBars: 60}})
	if err != nil {
		t.Fatal(err)
	}
	got := windowObservations{events: map[string][]replaymetrics.WindowStats{}}
	ctx, obs := replaymetrics.Observe(replaymetrics.Without(t.Context(), without...))
	ctx = replaymetrics.WithWindowSink(ctx, func(phase string, x replaymetrics.WindowStats) {
		if phase == "handoff" && p.ended != 1+len(got.events[phase]) {
			t.Fatalf("EndWindow missing at handoff %d", p.ended)
		}
		if phase == "afterTail" && p.ended != len(got.events[phase]) {
			t.Fatalf("early EndWindow %d", p.ended)
		}
		got.phases = append(got.phases, phase)
		got.events[phase] = append(got.events[phase], x)
	})
	_, err = svc.Run(ctx, job.Job.ID)
	if fail == 0 && err != nil || fail > 0 && !errors.Is(err, context.Canceled) || p.closed != 1 {
		t.Fatalf("run %v closed=%d", err, p.closed)
	}
	got.work = obs.Snapshot()
	return got
}

func TestReplayWindowPhases(t *testing.T) {
	feats := []string{"detach", "share", "exact"}
	got := runWindowObservation(t, 0, feats...)
	phases := []string{"beforeLoad", "loaded", "beforeMerge", "mergeHalf", "indexed", "played"}
	var want []string
	for i := range 3 {
		want = append(want, phases...)
		if i < 2 {
			want = append(want, "tailHalf", "tailEnd")
		}
		want = append(want, "afterTail", "handoff")
	}
	want = append(want, "persist")
	if !slices.Equal(want, got.phases) {
		t.Fatalf("phases=%v want %v", got.phases, want)
	}
	e := got.events
	if e["beforeLoad"][0].FromDay != 20240101 || e["beforeLoad"][0].ToDay != 20240229 || e["beforeLoad"][1].FromDay != 20240301 ||
		e["loaded"][0].Rows != 240 || e["indexed"][1].Built != 240 || e["indexed"][1].Rows != 480 || e["indexed"][1].Moved != 240 || e["indexed"][1].Allocations != 4 ||
		e["tailHalf"][1].OldRefs != 4 || e["tailEnd"][1].OldRefs != 4 || e["tailEnd"][1].Copied != 183 || e["afterTail"][1].Rows != 244 || e["afterTail"][2].Rows != 0 ||
		got.work["history_rows"] != 484 || got.work["index_rows"] != 484 {
		t.Fatalf("unexpected phase metrics %+v, work %v", e, got.work)
	}
	aborted := runWindowObservation(t, 2, feats...)
	if n := len(aborted.phases); n < 2 || !slices.Equal(aborted.phases[n-2:], []string{"beforeLoad", "aborted"}) {
		t.Fatalf("incomplete cancellation %v", aborted.phases)
	}
}

func TestReplayWindowSharedIndex(t *testing.T) {
	got := runWindowObservation(t, 0)
	if got.work["window_shares"] != 9 || got.work["index_rows"] != 484 || got.events["indexed"][1].Verified != 180 || got.events["indexed"][1].Built != 60 {
		t.Fatalf("expected 3 shares per window: %v indexed %+v", got.work, got.events["indexed"])
	}
	if disabled := runWindowObservation(t, 0, "share"); disabled.work["window_shares"] > 0 || disabled.events["indexed"][1].Built != 240 {
		t.Fatalf("new index despite opt-out: %v", disabled.work)
	}
}

func TestReplayWindowPrivateHistory(t *testing.T) {
	got := runWindowObservation(t, 0, "share", "exact")
	if got.work["window_detached"] != 2 || len(got.events["afterTail"]) != 3 {
		t.Fatalf("want two private handoffs and no final copy, got %v", got.work)
	}
	for i, n := range []int64{240, 244} {
		mid, last, end := got.events["tailHalf"][i], got.events["tailEnd"][i], got.events["afterTail"][i]
		if mid.OldRefs != 2 || last.OldRefs != 1 || last.Copied != 3*n/4 || end.Rows != n || end.Capacity != n || end.OldRefs != 0 {
			t.Fatalf("window %d old references or oversized tail: %+v %+v %+v", i, mid, last, end)
		}
	}
	for _, flag := range []string{"detach", "index"} {
		if work := runWindowObservation(t, 0, flag).work; work["window_detached"] != 0 {
			t.Fatalf("handoff despite %s disabled: %v", flag, work)
		}
	}
}

func TestReplayWindowExactMerge(t *testing.T) {
	got := runWindowObservation(t, 0, "share")
	if v := got.events["indexed"][1]; v.Rows != 480 || v.Capacity != v.Rows || got.work["window_exact"] != 8 {
		t.Fatalf("expected 8 exact expansions for 3 windows: %+v, work=%v", v, got.work)
	}
	if disabled := runWindowObservation(t, 0, "exact"); disabled.work["window_exact"] != 0 {
		t.Fatalf("exact merge despite disabled: %v", disabled.work)
	}
}

// The no-calendar fixture exercises the entire-range preloading fallback.
type preloadedReplay struct{ md.Provider }

func (p preloadedReplay) TradingDays(context.Context, md.CalendarRequest) ([]time.Time, error) {
	return nil, nil
}

func TestReplayWindowServiceEquivalence(t *testing.T) {
	const size = 32
	ref := runRecomputation(t, size)
	if ref.Counters["window_shares"] != 0 || ref.Counters["window_exact"] != 0 || ref.Counters["window_detached"] != 0 {
		t.Fatal("ordinary replay enabled frozen policies")
	}
	for _, mode := range []string{"frozen", "unmarked", "preloaded", "early", "late"} {
		t.Run(mode, func(t *testing.T) {
			got := runRecomputationWith(t, size, func(f *fixture) {
				var source md.Provider = f.provider
				switch mode {
				case "preloaded":
					source = preloadedReplay{source}
				case "early":
					source = &shiftedWindow{Provider: source, shift: 1}
				case "late":
					source = &shiftedWindow{Provider: source, shift: -1}
				}
				reader := &windowProbe{Provider: source}
				var selected md.Provider = &frozenWindowProbe{reader}
				if mode == "unmarked" {
					selected = reader
				}
				configureFrozenReplay(f, selected)
			})
			if mode == "late" {
				// Day 60 was omitted by this provider. Only the second window sees
				// the late row. It must revert to a full index and no sharing.
				if got.Counters["index_rows"] != 179*size || got.Counters["window_shares"] != size-1 || got.Counters["window_exact"] != 0 {
					t.Fatal(got.Counters)
				}
				return
			}
			if err := compareTrace(ref, got); err != nil {
				t.Fatal(err)
			}
			for _, key := range []string{"ma_points", "ma_hits", "fast_evals", "converted_bars"} {
				if got.Counters[key] != ref.Counters[key] {
					t.Fatalf("%s changed from %d to %d", key, ref.Counters[key], got.Counters[key])
				}
			}
			if mode == "frozen" {
				if got.Counters["window_shares"] != 2*(size-1) || got.Counters["window_detached"] != 1 || got.Counters["window_exact"] != size {
					t.Fatal(got.Counters)
				}
			} else if got.Counters["window_shares"] != 0 || got.Counters["window_detached"] != 0 || got.Counters["window_exact"] != 0 {
				t.Fatal("policy ran outside enabled path", got.Counters)
			}
		})
	}
}
