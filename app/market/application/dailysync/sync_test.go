package dailysync

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/agoXQ/QuantLab/app/market/domain/calendar"
	"github.com/agoXQ/QuantLab/app/market/domain/marketbar"
	"github.com/agoXQ/QuantLab/app/market/domain/security"
	"github.com/agoXQ/QuantLab/app/market/domain/valueobject"
)

type fakeSource struct {
	calls      map[string]int
	fail       string
	incomplete bool
}

func (f *fakeSource) FetchSecurities(context.Context, valueobject.Market) ([]*security.Security, error) {
	return []*security.Security{{StockCode: "600000"}}, nil
}
func (f *fakeSource) FetchCalendar(_ context.Context, _ valueobject.Market, r valueobject.DateRange) ([]calendar.TradingDay, error) {
	var out []calendar.TradingDay
	for d := r.Start; !d.After(r.End); d = d.AddDate(0, 0, 1) {
		if f.incomplete {
			continue
		}
		out = append(out, calendar.TradingDay{TradeDate: d, IsOpen: d.Weekday() != time.Saturday && d.Weekday() != time.Sunday})
	}
	return out, nil
}
func (f *fakeSource) FetchDailyMarket(_ context.Context, d time.Time) ([]*marketbar.MarketBar, error) {
	key := d.Format("2006-01-02")
	f.calls[key]++
	if f.fail == key {
		return nil, errors.New("provider down")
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
func (s *fakeStore) SaveMaster(context.Context, []*security.Security, []calendar.TradingDay) error {
	return nil
}
func (s *fakeStore) SaveDay(_ context.Context, d time.Time, b []*marketbar.MarketBar) error {
	if s.fail {
		return errors.New("disk full")
	}
	if b[0].DataVersion != Version {
		return errors.New("wrong version")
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
		t.Fatal("expected provider error")
	}
	if !store.done["2026-11-11"] || store.done["2026-11-12"] || src.calls["2026-11-12"] != 3 {
		t.Fatal("bad checkpoint/retry", store, src)
	}
	src.fail = ""
	if err := Run(ctx, src, store, o); err != nil {
		t.Fatal(err)
	}
	if src.calls["2026-11-11"] != 1 || store.saved != 3 {
		t.Fatal("resume repeated completed date or fetched weekend")
	}
	if err := Run(ctx, src, store, o); err != nil {
		t.Fatal(err)
	}
	if store.saved != 3 {
		t.Fatal("not idempotent")
	}
	o.RefreshDays = 3
	if err := Run(ctx, src, store, o); err != nil {
		t.Fatal(err)
	}
	if src.calls["2026-11-13"] != 2 || src.calls["2026-11-11"] != 1 {
		t.Fatal("bad refresh window")
	}
}
func TestIncompleteCalendarAndFailedPersistence(t *testing.T) {
	for _, incomplete := range []bool{true, false} {
		src := &fakeSource{calls: map[string]int{}, incomplete: incomplete}
		store := &fakeStore{done: map[string]bool{}, fail: true}
		err := Run(context.Background(), src, store, Options{Start: date("2026-11-13"), End: date("2026-11-13"), Attempts: 1})
		if err == nil || len(store.done) > 0 {
			t.Fatal("failed run marked complete")
		}
	}
}
func TestCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	err := Run(ctx, &fakeSource{}, &fakeStore{}, Options{Start: date("2026-11-13"), End: date("2026-11-13"), Attempts: 2})
	if !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}
