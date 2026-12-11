package dailysync

import (
	"context"
	"errors"
	"github.com/agoXQ/QuantLab/app/market/domain/marketbar"
	"testing"
	"time"
)

type fakeSource struct {
	calls       map[string]int
	fail, empty string
}

func (f *fakeSource) FetchRawDailyMarket(_ context.Context, d time.Time) ([]*marketbar.MarketBar, error) {
	key := d.Format("2006-01-02")
	f.calls[key]++
	if key == f.fail {
		return nil, errors.New("provider down")
	}
	if key == f.empty || d.Weekday() == time.Saturday || d.Weekday() == time.Sunday {
		return nil, nil
	}
	return []*marketbar.MarketBar{{StockCode: "600000", TradeDate: d}}, nil
}

type fakeStore struct {
	done  map[string]bool
	fail  bool
	saved int
}

func (s *fakeStore) Completed(_ context.Context, d time.Time) (bool, error) {
	return s.done[d.Format("2006-01-02")], nil
}
func (s *fakeStore) SaveDay(_ context.Context, d time.Time, b []*marketbar.MarketBar) error {
	if s.fail {
		return errors.New("disk full")
	}
	if b[0].DataVersion != Version || b[0].AdjFactor != 0 {
		return errors.New("wrong raw dataset")
	}
	s.done[d.Format("2006-01-02")] = true
	s.saved++
	return nil
}
func date(s string) time.Time { d, _ := time.Parse("2006-01-02", s); return d }
func TestResumeRetryAndRefresh(t *testing.T) {
	ctx := context.Background()
	src := &fakeSource{calls: map[string]int{}, fail: "2026-11-12"}
	store := &fakeStore{done: map[string]bool{}}
	o := Options{Start: date("2026-11-11"), End: date("2026-11-15"), Attempts: 3}
	if Run(ctx, src, store, o) == nil {
		t.Fatal("expected provider failure")
	}
	if !store.done["2026-11-11"] || store.done["2026-11-12"] || src.calls["2026-11-12"] != 3 {
		t.Fatal("bad checkpoint/retry")
	}
	src.fail = ""
	if err := Run(ctx, src, store, o); err != nil {
		t.Fatal(err)
	}
	if src.calls["2026-11-11"] != 1 || store.saved != 3 {
		t.Fatal("bad resume")
	}
	if err := Run(ctx, src, store, o); err != nil {
		t.Fatal(err)
	}
	if store.saved != 3 {
		t.Fatal("duplicate persistence")
	}
	o.RefreshDays = 3
	if err := Run(ctx, src, store, o); err != nil {
		t.Fatal(err)
	}
	if src.calls["2026-11-13"] != 2 || src.calls["2026-11-11"] != 1 {
		t.Fatal("bad refresh window")
	}
}
func TestEmptyDatesRemainPending(t *testing.T) {
	src := &fakeSource{calls: map[string]int{}, empty: "2026-11-13"}
	store := &fakeStore{done: map[string]bool{}}
	o := Options{Start: date(src.empty), End: date(src.empty), Attempts: 1}
	if err := Run(context.Background(), src, store, o); err != nil {
		t.Fatal(err)
	}
	if store.done[src.empty] {
		t.Fatal("empty response marked complete")
	}
	src.empty = ""
	if err := Run(context.Background(), src, store, o); err != nil {
		t.Fatal(err)
	}
	if store.saved != 1 {
		t.Fatal("unpublished date not recovered")
	}
}
func TestFailedPersistence(t *testing.T) {
	src := &fakeSource{calls: map[string]int{}}
	store := &fakeStore{done: map[string]bool{}, fail: true}
	if Run(context.Background(), src, store, Options{Start: date("2026-11-13"), End: date("2026-11-13"), Attempts: 1}) == nil || len(store.done) > 0 {
		t.Fatal("failed persistence checkpointed")
	}
}
func TestCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := Run(ctx, &fakeSource{}, &fakeStore{}, Options{Start: date("2026-11-13"), End: date("2026-11-13"), Attempts: 2}); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func TestKnownCalendarSkipsClosedDatesAndReportsUnpublishedSession(t *testing.T) {
	src := &fakeSource{calls: map[string]int{}, empty: "2026-11-13"}
	store := &fakeStore{done: map[string]bool{}}
	o := Options{Start: date("2026-11-12"), End: date("2026-11-15"), Attempts: 1, RefreshDays: 4,
		Sessions: map[string]bool{"2026-11-12": true, "2026-11-13": true}}
	if Run(context.Background(), src, store, o) == nil {
		t.Fatal("missing recent open session was reported as complete")
	}
	if len(src.calls) != 2 || store.saved != 1 || store.done[src.empty] {
		t.Fatalf("unexpected requests or checkpoints: %v, %v", src.calls, store.done)
	}
}
