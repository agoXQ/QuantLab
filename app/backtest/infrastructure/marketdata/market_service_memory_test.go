package marketdata

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"runtime"
	"slices"
	"testing"
	"time"

	dommarket "github.com/agoXQ/QuantLab/app/backtest/domain/marketdata"
	"github.com/agoXQ/QuantLab/app/backtest/domain/valueobject"
	marketbar "github.com/agoXQ/QuantLab/app/market/domain/marketbar"
	marketVO "github.com/agoXQ/QuantLab/app/market/domain/valueobject"
)

type batchBarRepositoryFunc func(context.Context, marketbar.BatchRangeQuery) (map[string][]*marketbar.MarketBar, error)

func (f batchBarRepositoryFunc) RangeBatch(ctx context.Context, q marketbar.BatchRangeQuery) (map[string][]*marketbar.MarketBar, error) {
	return f(ctx, q)
}

func memoryTestStockCodes(n int) []string {
	codes := make([]string, n)
	for i := range codes {
		codes[i] = fmt.Sprintf("%06d.SZ", i)
	}
	return codes
}

func TestLoadBarsBatchBoundsAndMapping(t *testing.T) {
	for _, n := range []int{1, 127, 128, 129, 256, 273} {
		t.Run(fmt.Sprint(n), func(t *testing.T) {
			codes := memoryTestStockCodes(n)
			if n > 128 {
				// Preserve unusual values and duplicates across batch boundaries.
				codes[0], codes[1], codes[2] = " mixed.sz ", "", "lower.sz"
				codes[128] = codes[0]
			}
			originalCodes := slices.Clone(codes)
			zone := time.FixedZone("test", 8*60*60)
			req := dommarket.BarsRequest{
				StockCodes: codes,
				Range: valueobject.DateRange{
					Start: time.Date(2023, 1, 2, 9, 30, 0, 123, zone),
					End:   time.Date(2025, 12, 31, 15, 0, 0, 456, zone),
				},
				DataVersion: "snapshot-v42",
			}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			want := make(map[string][]dommarket.Bar)
			seen, calls := 0, 0
			repo := batchBarRepositoryFunc(func(gotCtx context.Context, q marketbar.BatchRangeQuery) (map[string][]*marketbar.MarketBar, error) {
				calls++
				if gotCtx != ctx {
					t.Fatal("repository context changed")
				}
				if len(q.StockCodes) == 0 || len(q.StockCodes) > 128 {
					t.Fatalf("batch size = %d, want 1..128", len(q.StockCodes))
				}
				end := min(seen+128, len(codes))
				wantQuery := marketbar.BatchRangeQuery{
					StockCodes: originalCodes[seen:end], Period: marketVO.PeriodWeek,
					Range:       marketVO.DateRange{Start: req.Range.Start, End: req.Range.End},
					DataVersion: req.DataVersion, Limit: 10000,
				}
				if !reflect.DeepEqual(q, wantQuery) {
					t.Fatalf("query = %#v, want %#v", q, wantQuery)
				}
				seen = end
				raw := make(map[string][]*marketbar.MarketBar)
				for _, code := range q.StockCodes {
					raw[code] = nil
					want[code] = nil
					// Deliberately descending dates ensure conversion does not sort.
					for day := 3; day > 0; day-- {
						bar := &marketbar.MarketBar{
							StockCode: code + "/stored", TradeDate: req.Range.Start.AddDate(0, 0, day),
							Period: q.Period, Open: float64(day) + 0.25, High: 20.5,
							Low: 0.75, Close: 10.125, Volume: int64(day) * 12345,
							Amount: 98765.5, AdjFactor: 2.5, DataVersion: q.DataVersion,
						}
						raw[code] = append(raw[code], bar)
						want[code] = append(want[code], dommarket.Bar{
							StockCode: bar.StockCode, TradeDate: bar.TradeDate,
							Open: bar.Open, High: bar.High, Low: bar.Low, Close: bar.Close,
							Volume: bar.Volume, Amount: bar.Amount,
						})
					}
				}
				raw["unrequested"] = []*marketbar.MarketBar{{StockCode: "unrequested"}}
				return raw, nil
			})
			adapter := NewFromMarketServiceWithBars(nil, repo, marketVO.AdjustmentPre)
			adapter.period = marketVO.PeriodWeek
			got, err := adapter.LoadBars(ctx, req)
			if err != nil {
				t.Fatal(err)
			}
			if seen != n || calls != (n+127)/128 {
				t.Fatalf("queried %d/%d codes in %d calls", seen, n, calls)
			}
			if !reflect.DeepEqual(got, want) {
				t.Fatal("result differs from repository bar values, order, or requested keys")
			}
			if !reflect.DeepEqual(codes, originalCodes) {
				t.Fatal("request stock codes mutated")
			}
		})
	}
}

func TestLoadBarsBatchEmptyAndMissing(t *testing.T) {
	for _, tc := range []struct {
		name  string
		codes []string
		raw   map[string][]*marketbar.MarketBar
	}{
		{name: "nil codes"},
		{name: "empty codes", codes: []string{}, raw: map[string][]*marketbar.MarketBar{}},
		{name: "nil result", codes: memoryTestStockCodes(257)},
		{name: "empty result", codes: memoryTestStockCodes(257), raw: map[string][]*marketbar.MarketBar{}},
		{name: "missing nil and empty bars", codes: []string{"missing", "nil", "empty"}, raw: map[string][]*marketbar.MarketBar{"nil": nil, "empty": {}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			repo := batchBarRepositoryFunc(func(_ context.Context, q marketbar.BatchRangeQuery) (map[string][]*marketbar.MarketBar, error) {
				calls++
				if len(tc.codes) == 0 && !reflect.DeepEqual(q.StockCodes, tc.codes) {
					t.Fatalf("nil/empty codes changed: %#v", q.StockCodes)
				}
				if q.Range != (marketVO.DateRange{}) || q.DataVersion != "" || q.Period != marketVO.PeriodDay || q.Limit != 10000 {
					t.Fatalf("zero request values changed: %#v", q)
				}
				return tc.raw, nil
			})
			got, err := NewFromMarketServiceWithBars(nil, repo, marketVO.AdjustmentPre).LoadBars(context.Background(), dommarket.BarsRequest{StockCodes: tc.codes})
			if err != nil || got == nil || len(got) != len(tc.codes) {
				t.Fatalf("result = %#v, err = %v", got, err)
			}
			if calls != max(1, (len(tc.codes)+127)/128) {
				t.Fatalf("repository calls = %d", calls)
			}
			for _, code := range tc.codes {
				bars, ok := got[code]
				if !ok || bars == nil || len(bars) != 0 {
					t.Fatalf("%q: got %#v (present %v), want non-nil empty slice", code, bars, ok)
				}
			}
		})
	}
}

func TestLoadBarsBatchErrors(t *testing.T) {
	for _, tc := range []struct {
		name   string
		codes  []string
		failAt int
		err    error
	}{
		{"first batch", memoryTestStockCodes(385), 1, errors.New("first batch failed")},
		{"middle batch", memoryTestStockCodes(385), 2, errors.New("middle batch failed")},
		{"last batch", memoryTestStockCodes(385), 4, errors.New("last batch failed")},
		{"canceled", memoryTestStockCodes(385), 2, context.Canceled},
		{"nil codes", nil, 1, errors.New("nil query failed")},
		{"empty codes", []string{}, 1, errors.New("empty query failed")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			repo := batchBarRepositoryFunc(func(_ context.Context, q marketbar.BatchRangeQuery) (map[string][]*marketbar.MarketBar, error) {
				calls++
				raw := make(map[string][]*marketbar.MarketBar)
				for _, code := range q.StockCodes {
					raw[code] = []*marketbar.MarketBar{{StockCode: code, Close: 42}}
				}
				if calls == tc.failAt {
					return raw, tc.err
				}
				return raw, nil
			})
			got, err := NewFromMarketServiceWithBars(nil, repo, marketVO.AdjustmentPre).LoadBars(context.Background(), dommarket.BarsRequest{StockCodes: tc.codes})
			if got != nil || err != tc.err || calls != tc.failAt {
				t.Fatalf("result nil = %v, err = %v, calls = %d; want nil, %v, %d", got == nil, err, calls, tc.err, tc.failAt)
			}
		})
	}
}

// Allocate fresh rows on every query, as the SQL repository does. Retaining a
// prebuilt fixture here would hide the raw-bar lifetime benefit of batching.
type allocatingBatchBarRepository struct {
	barsPerStock int
	maxRawBars   int
}

func (r *allocatingBatchBarRepository) RangeBatch(_ context.Context, q marketbar.BatchRangeQuery) (map[string][]*marketbar.MarketBar, error) {
	r.maxRawBars = max(r.maxRawBars, len(q.StockCodes)*r.barsPerStock)
	raw := make(map[string][]*marketbar.MarketBar, len(q.StockCodes))
	for _, code := range q.StockCodes {
		bars := make([]*marketbar.MarketBar, 0, r.barsPerStock)
		for day := 0; day < r.barsPerStock; day++ {
			bars = append(bars, &marketbar.MarketBar{
				StockCode: code, TradeDate: q.Range.Start.AddDate(0, 0, day),
				Period: q.Period, Open: 10.25, High: 11.5, Low: 9.75, Close: 10.5,
				Volume: 123456, Amount: 1234567.5, AdjFactor: 1, DataVersion: q.DataVersion,
			})
		}
		raw[code] = bars
	}
	return raw, nil
}

// Keep the former single-query implementation as a benchmark baseline.
func legacyLoadBarsBatch(ctx context.Context, a *FromMarketService, req dommarket.BarsRequest) (map[string][]dommarket.Bar, error) {
	raw, err := a.bars.RangeBatch(ctx, marketbar.BatchRangeQuery{
		StockCodes: req.StockCodes, Period: a.period, Range: toMarketRange(req.Range),
		DataVersion: req.DataVersion, Limit: 10000,
	})
	if err != nil {
		return nil, err
	}
	out := make(map[string][]dommarket.Bar, len(req.StockCodes))
	for _, code := range req.StockCodes {
		out[code] = convertBars(raw[code])
	}
	return out, nil
}

func BenchmarkLoadBarsBatchMemory(b *testing.B) {
	req := dommarket.BarsRequest{
		StockCodes: memoryTestStockCodes(1024), DataVersion: "snapshot-v42",
		Range: valueobject.DateRange{Start: time.Date(2023, 1, 1, 0, 0, 0, 0, time.UTC)},
	}
	for _, name := range []string{"bounded128", "legacy"} {
		b.Run(name, func(b *testing.B) {
			repo := &allocatingBatchBarRepository{barsPerStock: 750}
			adapter := NewFromMarketServiceWithBars(nil, repo, marketVO.AdjustmentPre)
			load := adapter.loadBarsBatch
			if name == "legacy" {
				load = func(ctx context.Context, req dommarket.BarsRequest) (map[string][]dommarket.Bar, error) {
					return legacyLoadBarsBatch(ctx, adapter, req)
				}
			}
			ctx := context.Background()
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				got, err := load(ctx, req)
				if err != nil || len(got) != len(req.StockCodes) {
					b.Fatalf("loaded %d stocks, err = %v", len(got), err)
				}
				runtime.KeepAlive(got)
			}
			// This is the largest raw query result, not a heap/RSS measurement.
			b.ReportMetric(float64(repo.maxRawBars), "max-raw-bars/op")
		})
	}
}
