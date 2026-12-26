package marketdata

import (
	"context"
	"errors"
	"testing"
	"time"

	dommarket "github.com/agoXQ/QuantLab/app/backtest/domain/marketdata"
	"github.com/agoXQ/QuantLab/app/market/domain/marketbar"
	marketVO "github.com/agoXQ/QuantLab/app/market/domain/valueobject"
	"github.com/agoXQ/QuantLab/pkg/replaymetrics"
)

func TestObservedReplayBatches(t *testing.T) {
	ctx, c := replaymetrics.Observe(t.Context())
	repo := batchBarRepositoryFunc(func(_ context.Context, q marketbar.BatchRangeQuery) (map[string][]*marketbar.MarketBar, error) {
		code := q.StockCodes[0]
		return map[string][]*marketbar.MarketBar{code: {{StockCode: code}, {StockCode: code}}}, nil
	})
	provider := NewFromMarketServiceWithBars(nil, repo, marketVO.AdjustmentPre)
	if _, err := provider.LoadBars(ctx, dommarket.BarsRequest{StockCodes: memoryTestStockCodes(129)}); err != nil {
		t.Fatal(err)
	}
	got := c.Snapshot()
	if got["batch_calls"] != 2 || got["ordinary_rows"] != 4 {
		t.Fatalf("expected two batches and four converted rows, got %v", got)
	}
}

type dailyWindowRecorder struct {
	general, daily int
	err            error
	unadjusted     bool
}

func (r *dailyWindowRecorder) RangeBatch(_ context.Context, q marketbar.BatchRangeQuery) (map[string][]*marketbar.MarketBar, error) {
	r.general++
	return nil, nil
}

func (r *dailyWindowRecorder) RangeDailyWindow(_ context.Context, q marketbar.BatchRangeQuery) (map[string][]*marketbar.MarketBar, error) {
	r.daily++
	if q.Limit != 10000 || q.Period != marketVO.PeriodDay || q.DataVersion != "v" || len(q.StockCodes) > 128 {
		return nil, errors.New("wrong window arguments")
	}
	if r.err != nil {
		return nil, r.err
	}
	version := "v"
	if r.unadjusted {
		version = marketbar.RawDailyVersion
	}
	rows := map[string][]*marketbar.MarketBar{}
	for i, code := range q.StockCodes {
		if code != "missing" {
			rows[code] = []*marketbar.MarketBar{{StockCode: code, DataVersion: version, Close: float64(i + 1)}}
		}
	}
	return rows, nil
}

func TestDailyWindowOptIn(t *testing.T) {
	day := time.Date(2024, 2, 29, 0, 0, 0, 0, time.UTC)
	for _, n := range []int{127, 128, 129} {
		repo := new(dailyWindowRecorder)
		a := NewFromMarketServiceWithBars(nil, repo, marketVO.AdjustmentPre)
		q := dommarket.BarsRequest{StockCodes: memoryTestStockCodes(n), DataVersion: "v"}
		q.Range.Start, q.Range.End = day, day
		q.StockCodes[0], q.StockCodes[1] = "missing", "Mixed.SZ"
		got, err := a.LoadBars(t.Context(), q)
		if err != nil || repo.daily != (n+127)/128 || repo.general != 0 {
			t.Fatalf("n=%d daily=%d generic=%d err=%v", n, repo.daily, repo.general, err)
		}
		if got["missing"] == nil || len(got["missing"]) != 0 || len(got["Mixed.SZ"]) != 1 || got["Mixed.SZ"][0].Close != 2 || len(got) != n {
			t.Fatal("window mapping changed")
		}
		if _, err := a.LoadBars(replaymetrics.Without(t.Context(), "daily"), q); err != nil || repo.general != (n+127)/128 {
			t.Fatal("comparison path", err)
		}
		a.period = marketVO.PeriodWeek
		if _, err := a.LoadBars(t.Context(), q); err != nil || repo.general != 2*((n+127)/128) {
			t.Fatal("weekly fallback", err)
		}
		a.period = marketVO.PeriodDay
		repo.err = context.Canceled
		if got, err := a.LoadBars(t.Context(), q); !errors.Is(err, context.Canceled) || got != nil {
			t.Fatal("window error swallowed", got, err)
		}
		repo.err = nil
		repo.unadjusted = true
		if got, err := a.LoadBars(t.Context(), q); err == nil || got != nil {
			t.Fatal("missing adjustment factor accepted")
		}
	}
}
