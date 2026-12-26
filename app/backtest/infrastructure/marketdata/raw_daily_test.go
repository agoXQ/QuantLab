package marketdata

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/agoXQ/QuantLab/app/backtest/application/backtest"
	dom "github.com/agoXQ/QuantLab/app/backtest/domain/marketdata"
	"github.com/agoXQ/QuantLab/app/market/domain/marketbar"
	marketVO "github.com/agoXQ/QuantLab/app/market/domain/valueobject"
	"github.com/agoXQ/QuantLab/pkg/replaydata"
	"github.com/agoXQ/QuantLab/pkg/replaymetrics"
)

type rawDailyFixture struct {
	dailyWindowRecorder
	calls  int
	stream func(marketbar.BatchRangeQuery, func(marketbar.RawDailyRow) error) (bool, error)
}

func (r *rawDailyFixture) StreamRawDaily(_ context.Context, q marketbar.BatchRangeQuery, emit func(marketbar.RawDailyRow) error) (bool, error) {
	r.calls++
	return r.stream(q, emit)
}

func rawWindow(days int, codes ...string) dom.BarsRequest {
	q := dom.BarsRequest{StockCodes: codes, DataVersion: "v"}
	q.Range.Start = time.Date(2024, 2, 1, 0, 0, 0, 0, time.UTC)
	q.Range.End = q.Range.Start.AddDate(0, 0, days-1)
	return q
}

func TestRawDailyOrder(t *testing.T) {
	for _, n := range []int{59, 60, 61} {
		q := rawWindow(n, "Mixed", "A", "B", "missing")
		d := func(i int) time.Time { return q.Range.Start.AddDate(0, 0, i) }
		date := func(i int) string { return d(i).Format(time.DateOnly) }
		repo := &rawDailyFixture{}
		future := 1.0
		repo.stream = func(q marketbar.BatchRangeQuery, emit func(marketbar.RawDailyRow) error) (bool, error) {
			for i := range n {
				mixed := i
				if i == 0 {
					mixed = n - 1
				} else if i == n-1 {
					mixed = 0
				}
				for _, v := range []struct {
					code string
					i    int
				}{{"A", i}, {"B", n - 1 - i}, {"Mixed", mixed}} {
					if v.i == 3 {
						continue
					}
					price := float64(v.i + 1)
					if v.i == n-1 {
						price = future
					}
					if err := emit(marketbar.RawDailyRow{StockCode: v.code, TradeDate: d(v.i), Close: price}); err != nil {
						return false, err
					}
				}
			}
			return true, nil
		}
		provider := NewFromMarketServiceWithBars(nil, repo, marketVO.AdjustmentNone)
		ctx, c := replaymetrics.Observe(t.Context())
		got, err := provider.LoadBars(ctx, q)
		if err != nil {
			t.Fatal(err)
		}
		for _, code := range q.StockCodes[:3] {
			if len(got[code]) != n-1 || !slices.IsSortedFunc(got[code], func(a, b dom.Bar) int { return a.TradeDate.Compare(b.TradeDate) }) {
				t.Fatalf("unordered %s before ApplySessions, n=%d", code, n)
			}
		}
		if got["missing"] == nil || len(got["missing"]) != 0 {
			t.Fatal("missing mapping")
		}
		if m := c.Snapshot(); m["ordinary_asc"] != 1 || m["ordinary_desc"] != 1 || m["ordinary_mixed"] != 1 {
			t.Fatal(m)
		}
		sessions := &replaydata.Sessions{Listing: map[string]string{"Mixed": date(1)}, Delisting: map[string]string{"Mixed": date(n - 1)}, Halts: map[string]map[string]replaydata.Halt{"Mixed": {date(3): {Close: 13}}}}
		if err := backtest.ApplySessions(got, sessions, q.StockCodes, q.Range.Start, q.Range.End); err != nil {
			t.Fatal(err)
		}
		bars := got["Mixed"]
		if len(bars) != n-2 || !bars[0].TradeDate.Equal(d(1)) || !bars[2].Halted || !bars[len(bars)-1].TradeDate.Equal(d(n-2)) {
			t.Fatal("session clipping")
		}
		future = 1e10
		next, err := provider.LoadBars(ctx, q)
		if err != nil {
			t.Fatal(err)
		}
		if err = backtest.ApplySessions(next, sessions, q.StockCodes, q.Range.Start, q.Range.End); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(next["Mixed"], bars) || !reflect.DeepEqual(next["B"][:n-2], got["B"][:n-2]) {
			t.Fatal("future affected history")
		}
	}
}

func TestRawDailyDuplicateDate(t *testing.T) {
	repo := new(rawDailyFixture)
	repo.stream = func(q marketbar.BatchRangeQuery, emit func(marketbar.RawDailyRow) error) (bool, error) {
		for _, date := range []time.Time{q.Range.Start, q.Range.End, q.Range.Start} {
			if err := emit(marketbar.RawDailyRow{StockCode: "A", TradeDate: date}); err != nil {
				return false, err
			}
		}
		return true, nil
	}
	got, err := NewFromMarketServiceWithBars(nil, repo, marketVO.AdjustmentNone).LoadBars(t.Context(), rawWindow(3, "A"))
	if err == nil || got != nil || repo.daily != 0 || repo.general != 0 {
		t.Fatalf("duplicate accepted or retried: %v", err)
	}
}

func TestRawDailyFillCapacity(t *testing.T) {
	for _, n := range []int{1, 33, 60, 128} {
		q := rawWindow(90, memoryTestStockCodes(129)...)
		if n > 90 {
			q = rawWindow(n, q.StockCodes...)
		}
		repo := new(rawDailyFixture)
		repo.stream = func(q marketbar.BatchRangeQuery, emit func(marketbar.RawDailyRow) error) (bool, error) {
			for _, code := range q.StockCodes {
				for i := range n {
					row := marketbar.RawDailyRow{StockCode: code, TradeDate: q.Range.Start.AddDate(0, 0, i), Open: 3, High: 4, Low: 1, Close: float64(i), Volume: 12, Amount: 99}
					if err := emit(row); err != nil {
						return false, err
					}
				}
			}
			return true, nil
		}
		p := NewFromMarketServiceWithBars(nil, repo, marketVO.AdjustmentNone)
		ctx, c := replaymetrics.Observe(t.Context())
		got, err := p.LoadBars(ctx, q)
		if err != nil || repo.calls != 2 || len(got) != 129 {
			t.Fatal(err, repo.calls)
		}
		capacity := 1
		for capacity < n {
			capacity *= 2
		}
		for _, code := range q.StockCodes {
			if len(got[code]) != n || cap(got[code]) != capacity {
				t.Fatalf("n=%d cap=%d want %d", n, cap(got[code]), capacity)
			}
		}
		m := c.Snapshot()
		if m["ordinary_filled"] != 2 || m["ordinary_capacity"] != int64(129*capacity) || m["ordinary_unused"] != int64(129*(capacity-n)) || m["ordinary_overlap_peak"] != int64(capacity+capacity/2) || m["ordinary_window_peak"] != int64(129*capacity+capacity/2) {
			t.Fatalf("missing direct-fill or capacity accounting n=%d, counters=%v", n, m)
		}
		without, control := replaymetrics.Observe(replaymetrics.Without(t.Context(), "fill"))
		baseline, err := p.LoadBars(without, q)
		if err != nil || !reflect.DeepEqual(got, baseline) || control.Snapshot()["ordinary_filled"] != 0 {
			t.Fatal("copy vs fill mismatch", err)
		}
		got[q.StockCodes[0]][0].Close = 42
		if got[q.StockCodes[128]][0].Close == 42 {
			t.Fatal("aliased slices")
		}
	}
}

func TestRawDailyFillMapping(t *testing.T) {
	q := rawWindow(5, memoryTestStockCodes(129)...)
	q.StockCodes[0], q.StockCodes[1], q.StockCodes[2], q.StockCodes[3], q.StockCodes[128] = "A", "mixed", " mixed ", "A", "A"
	repo := new(rawDailyFixture)
	repo.stream = func(q marketbar.BatchRangeQuery, emit func(marketbar.RawDailyRow) error) (bool, error) {
		for i := 0; i < 5; i++ {
			if err := emit(marketbar.RawDailyRow{StockCode: "A", TradeDate: q.Range.Start.AddDate(0, 0, i), Close: float64(repo.calls)}); err != nil {
				return false, err
			}
		}
		if repo.calls == 1 {
			return true, emit(marketbar.RawDailyRow{StockCode: "MIXED", TradeDate: q.Range.Start})
		}
		return true, nil
	}
	p := NewFromMarketServiceWithBars(nil, repo, marketVO.AdjustmentNone)
	got, err := p.LoadBars(t.Context(), q)
	if err != nil || len(got["A"]) != 5 || cap(got["A"]) != 5 || got["A"][0].Close != 2 {
		t.Fatal("cross-batch overwrite", got["A"], err)
	}
	for _, code := range []string{"mixed", " mixed ", q.StockCodes[4]} {
		if got[code] == nil || cap(got[code]) != 0 {
			t.Fatalf("missing %q", code)
		}
	}
	if _, ok := got["MIXED"]; ok {
		t.Fatal("normalized key leaked")
	}
	repo = new(rawDailyFixture)
	p = NewFromMarketServiceWithBars(nil, repo, marketVO.AdjustmentNone)
	for _, r := range []dom.BarsRequest{rawWindow(129, "A"), rawWindow(2)} {
		if _, err := p.LoadBars(t.Context(), r); err != nil {
			t.Fatal(err)
		}
	}
	if repo.daily != 2 || repo.calls != 0 {
		t.Fatal("wrong guard", repo)
	}
}

func TestRawDailyNoRetryAfterRows(t *testing.T) {
	for _, reason := range []string{"scan", "close", "cancel", "refused-after-row", "over-limit"} {
		t.Run(reason, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			repo := new(rawDailyFixture)
			repo.stream = func(q marketbar.BatchRangeQuery, emit func(marketbar.RawDailyRow) error) (bool, error) {
				b := marketbar.RawDailyRow{StockCode: "A", TradeDate: q.Range.Start}
				if err := emit(b); err != nil {
					return false, err
				}
				switch reason {
				case "cancel":
					cancel()
					return true, nil
				case "refused-after-row":
					return false, nil
				case "over-limit":
					return true, emit(b)
				default:
					return true, errors.New(reason)
				}
			}
			got, err := NewFromMarketServiceWithBars(nil, repo, marketVO.AdjustmentNone).LoadBars(ctx, rawWindow(1, "A"))
			if err == nil || got != nil || repo.calls != 1 || repo.daily != 0 || repo.general != 0 {
				t.Fatalf("%s %v %v %+v", reason, got, err, repo)
			}
		})
	}
}

// A field of newly listed or halted stocks may hit the growth boundary
// together. Only a bounded tail may survive the LoadBars call.
func TestRawDailySparseWindow(t *testing.T) {
	for _, n := range []int{33, 60, 65} {
		t.Run(fmt.Sprint(n), func(t *testing.T) {
			const stocks = 5166
			q := rawWindow(128, memoryTestStockCodes(stocks)...)
			repo := new(rawDailyFixture)
			repo.stream = func(q marketbar.BatchRangeQuery, emit func(marketbar.RawDailyRow) error) (bool, error) {
				for _, code := range q.StockCodes {
					for i := range n {
						row := marketbar.RawDailyRow{StockCode: code, TradeDate: q.Range.Start.AddDate(0, 0, i), Close: float64(i)}
						if err := emit(row); err != nil {
							return false, err
						}
					}
				}
				return true, nil
			}
			ctx, c := replaymetrics.Observe(t.Context())
			got, err := NewFromMarketServiceWithBars(nil, repo, marketVO.AdjustmentNone).LoadBars(ctx, q)
			if err != nil || len(got) != stocks || repo.calls != 41 {
				t.Fatal(err, len(got), repo.calls)
			}
			var spare int
			for _, code := range q.StockCodes {
				bars := got[code]
				if len(bars) != n || bars[n-1].Close != float64(n-1) || bars[0].StockCode != code || bars[0].Close != 0 {
					t.Fatalf("wrong result or alias for %s", code)
				}
				spare += cap(bars) - len(bars)
				bars[0].Close = -1
			}
			m := c.Snapshot()
			t.Logf("n=%d spare=%d peak=%d compacted=%d", n, spare, m["ordinary_window_peak"], m["ordinary_compacted"])
			if spare > 32768 || m["ordinary_unused"] != int64(spare) || m["ordinary_capacity"] != int64(stocks*n+spare) || m["ordinary_window_peak"] > int64(stocks*n+32768+128*128+128) {
				t.Fatalf("excess window storage, spare=%d counters=%v", spare, m)
			}
			if (n == 60) != (m["ordinary_compacted"] == 0) {
				t.Fatal("unexpected compaction", m)
			}
		})
	}
}
