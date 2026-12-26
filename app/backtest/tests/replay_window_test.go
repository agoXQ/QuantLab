package tests

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	app "github.com/agoXQ/QuantLab/app/backtest/application/backtest"
	job "github.com/agoXQ/QuantLab/app/backtest/domain/backtestjob"
	md "github.com/agoXQ/QuantLab/app/backtest/domain/marketdata"
	vo "github.com/agoXQ/QuantLab/app/backtest/domain/valueobject"
)

func TestReplayWindowObservations(t *testing.T) {
	const size = 12
	got := runRecomputation(t, size).Counters
	if got["history_rows"] != size*60 || got["index_rows"] != size*120 {
		t.Fatalf("unexpected work: history=%d indexed=%d; want %d and %d", got["history_rows"], got["index_rows"], size*60, size*120)
	}
}

type windowProbe struct {
	md.Provider
	opened, ended, closed, loads int
	failLoad                     int
}

func (p *windowProbe) BeginWindowReuse() func() { p.opened++; return func() { p.closed++ } }
func (p *windowProbe) EndWindow()               { p.ended++ }
func (p *windowProbe) LoadBars(ctx context.Context, q md.BarsRequest) (map[string][]md.Bar, error) {
	p.loads++
	if p.failLoad == p.loads {
		return nil, context.Canceled
	}
	return p.Provider.LoadBars(ctx, q)
}

func TestReplayWindowLifetime(t *testing.T) {
	for _, tc := range []struct {
		name        string
		frozen      bool
		fail, ended int
	}{
		{"normal", false, 0, 0}, {"frozen", true, 0, 2}, {"second load cancelled", true, 2, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			days := daily(time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC), 61)
			f.provider.SetCalendar(days)
			f.provider.SetBars("A", linearBars(days, 10, .01))
			p := &windowProbe{Provider: f.provider, failLoad: tc.fail}
			f.deps.MarketData = p
			f.deps.OpenFrozen = func(context.Context, *job.BacktestJob) (md.Provider, error) { return p, nil }
			svc := app.NewService(f.deps)
			c, err := svc.Create(t.Context(), app.CreateBacktestRequest{UserID: 1, Formula: "CLOSE>0", Universe: []string{"A"}, InitialCapital: 1e6, Range: vo.DateRange{Start: days[0], End: days[len(days)-1]}, Config: job.DefaultConfig()})
			if err != nil {
				t.Fatal(err)
			}
			want := 0
			if tc.frozen {
				want = 1
				c.Job.Config.SnapshotID = "fixture"
				if err := f.deps.Jobs.Update(t.Context(), c.Job); err != nil {
					t.Fatal(err)
				}
			}
			_, err = svc.Run(t.Context(), c.Job.ID)
			if tc.fail == 0 && err != nil || tc.fail != 0 && !errors.Is(err, context.Canceled) {
				t.Fatalf("run: %v", err)
			}
			if p.loads != 2 || p.opened != want || p.ended != tc.ended || p.closed != want {
				t.Fatalf("loads=%d begin=%d end=%d release=%d", p.loads, p.opened, p.ended, p.closed)
			}
		})
	}
}

type windowArchive struct {
	job.Repository
	source md.Provider
}

func (a windowArchive) ArchivedInput(ctx context.Context, id int64) (*job.ReplayArchive, error) {
	j, err := a.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	days, err := a.source.TradingDays(ctx, md.CalendarRequest{Range: j.Range})
	if err != nil {
		return nil, err
	}
	bars, err := a.source.LoadBars(ctx, md.BarsRequest{StockCodes: j.Universe, Range: j.Range})
	return &job.ReplayArchive{Calendar: days, Bars: bars, OriginalCreatedAt: j.CreatedAt}, err
}

// Slide the split point by one day without changing the full input.
// A provider returning a later day early or an earlier day late is unsafe
// for a history-free index, even if each returned slice is sorted.
type shiftedWindow struct {
	md.Provider
	shift, loads int
}

func (p *shiftedWindow) LoadBars(ctx context.Context, q md.BarsRequest) (map[string][]md.Bar, error) {
	p.loads++
	if p.loads == 1 {
		q.Range.End = q.Range.End.AddDate(0, 0, p.shift)
	} else {
		q.Range.Start = q.Range.Start.AddDate(0, 0, p.shift)
	}
	return p.Provider.LoadBars(ctx, q)
}

func TestReplayWindowFallback(t *testing.T) {
	const size = 12
	ref := runRecomputation(t, size)
	for _, tc := range []struct {
		name  string
		shift int
	}{{"archive", 0}, {"early", 1}, {"late", -1}} {
		t.Run(tc.name, func(t *testing.T) {
			got := runRecomputationWith(t, size, func(f *fixture) {
				if tc.shift == 0 {
					f.deps.Jobs = windowArchive{f.deps.Jobs, f.provider}
				} else {
					f.deps.MarketData = &shiftedWindow{Provider: f.provider, shift: tc.shift}
				}
			})
			rows := int64((120 + 60 + tc.shift) * size)
			if got.Counters["index_rows"] != rows {
				t.Fatalf("indexed %d rows, want full index of %d", got.Counters["index_rows"], rows)
			}
			// Late delivery leaves a missing quote at the previous close.
			if tc.shift >= 0 {
				if err := compareTrace(ref, got); err != nil {
					t.Fatal(err)
				}
			}
		})
	}
}

func TestReplayWindowFirstDifference(t *testing.T) {
	ref, got := runRecomputation(t, 12), runRecomputation(t, 12)
	i := len(got.Orders) / 2
	changed := got.Orders[i]
	changed.FilledPrice++
	got.Orders = got.Orders[:i+1]
	err := compareTrace(ref, got)
	if err == nil || !strings.Contains(err.Error(), changed.StockCode) || !strings.Contains(err.Error(), changed.SubmittedAt.Format(time.DateOnly)) || !strings.Contains(err.Error(), "FilledPrice") {
		t.Fatalf("first changed order hidden by different count: %v", err)
	}
}
