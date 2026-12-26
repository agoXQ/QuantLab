package marketdata

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	dommarket "github.com/agoXQ/QuantLab/app/backtest/domain/marketdata"
	"github.com/agoXQ/QuantLab/app/backtest/domain/valueobject"
	appMarket "github.com/agoXQ/QuantLab/app/market/application/market"
	marketErr "github.com/agoXQ/QuantLab/app/market/domain/errors"
	marketbar "github.com/agoXQ/QuantLab/app/market/domain/marketbar"
	marketVO "github.com/agoXQ/QuantLab/app/market/domain/valueobject"
	"github.com/agoXQ/QuantLab/pkg/replaymetrics"
)

type batchBarRepository interface {
	RangeBatch(ctx context.Context, query marketbar.BatchRangeQuery) (map[string][]*marketbar.MarketBar, error)
}

// The replay provider alone opts in. The repository checks both the
// requested window and relation constraints before skipping per-stock ranking.
type dailyWindowRepository interface {
	RangeDailyWindow(context.Context, marketbar.BatchRangeQuery) (map[string][]*marketbar.MarketBar, error)
}

const stockCodeBatchSize = 128

// FromMarketService is a marketdata.Provider backed by the in-process
// Market Data application service. It is the default wiring when the
// monolith deploys Backtest and Market in the same binary; a gRPC adapter
// is the natural drop-in replacement once the services split.
//
// The adapter requests pre-adjusted prices so the engine never has to
// re-apply factors mid-replay; this matches the design rule that all bars
// hitting Backtest carry the same adjustment basis.
type FromMarketService struct {
	svc        appMarket.Service
	bars       batchBarRepository
	period     marketVO.Period
	adjustment marketVO.Adjustment
}

// NewFromMarketService wires the adapter using day bars and the configured
// adjustment mode. Empty / invalid adjustment falls back to the platform
// default ("pre", forward-adjusted).
func NewFromMarketService(svc appMarket.Service, adjustment marketVO.Adjustment) *FromMarketService {
	return NewFromMarketServiceWithBars(svc, nil, adjustment)
}

// NewFromMarketServiceWithBars wires the adapter with an optional batch bar repository.
func NewFromMarketServiceWithBars(svc appMarket.Service, bars batchBarRepository, adjustment marketVO.Adjustment) *FromMarketService {
	if !adjustment.IsValid() {
		adjustment = marketVO.AdjustmentPre
	}
	return &FromMarketService{
		svc:        svc,
		bars:       bars,
		period:     marketVO.PeriodDay,
		adjustment: adjustment,
	}
}

// LoadBars implements marketdata.Provider.
func (a *FromMarketService) LoadBars(ctx context.Context, req dommarket.BarsRequest) (map[string][]dommarket.Bar, error) {
	if a.bars != nil {
		return a.loadBarsBatch(ctx, req)
	}
	out := make(map[string][]dommarket.Bar, len(req.StockCodes))
	rng := toMarketRange(req.Range)
	for _, code := range req.StockCodes {
		bars, err := a.svc.GetBars(ctx, appMarket.GetBarsQuery{
			StockCode:   code,
			Period:      a.period,
			Range:       rng,
			Adjustment:  a.adjustment,
			DataVersion: req.DataVersion,
		})
		if err != nil {
			if errors.Is(err, marketErr.ErrInvalidAdjustment) {
				return nil, err
			}
			out[code] = nil
			continue
		}
		converted := make([]dommarket.Bar, len(bars.Items))
		for i, b := range bars.Items {
			converted[i] = dommarket.Bar{
				StockCode: b.StockCode,
				TradeDate: b.TradeDate,
				Open:      b.Open,
				High:      b.High,
				Low:       b.Low,
				Close:     b.Close,
				Volume:    b.Volume,
				Amount:    b.Amount,
			}
		}
		out[code] = converted
	}
	return out, nil
}

func (a *FromMarketService) loadBarsBatch(ctx context.Context, req dommarket.BarsRequest) (map[string][]dommarket.Bar, error) {
	out := make(map[string][]dommarket.Bar, len(req.StockCodes))
	read := a.bars.RangeBatch
	var stream rawDailyRepository
	var window windowStorage
	if repo, ok := a.bars.(dailyWindowRepository); ok && a.period == marketVO.PeriodDay && !replaymetrics.Disabled(ctx, "daily") {
		read = repo.RangeDailyWindow
		if a.adjustment == marketVO.AdjustmentNone {
			stream, _ = a.bars.(rawDailyRepository)
		}
	}
	// Convert one batch at a time so raw bars for the entire universe do not
	// remain live alongside the converted bars. Still query once for empty input.
	for start := 0; ; start += stockCodeBatchSize {
		end := min(start+stockCodeBatchSize, len(req.StockCodes))
		codes := req.StockCodes[start:end]
		replaymetrics.Add(ctx, "batch_calls", 1)
		q := marketbar.BatchRangeQuery{
			StockCodes:  codes,
			Period:      a.period,
			Range:       toMarketRange(req.Range),
			DataVersion: req.DataVersion,
			Limit:       10000,
		}
		if stream != nil && q.RawDailyDays() != 0 {
			handled, err := streamBatch(ctx, stream, q, out, &window)
			if err != nil {
				return nil, err
			}
			if handled {
				if end == len(req.StockCodes) {
					return out, nil
				}
				continue
			}
			// A refusal can suppress further probes in this request only.
			stream = nil
		}
		if replaymetrics.Enabled(ctx) {
			for _, code := range codes {
				if strings.TrimSpace(code) != "" {
					replaymetrics.Add(ctx, "ordinary_sql", 1)
					break
				}
			}
		}
		raw, err := read(ctx, q)
		if err != nil {
			return nil, err
		}
		var converted int64
		for _, code := range codes {
			if a.adjustment != marketVO.AdjustmentNone {
				for _, bar := range raw[code] {
					if bar.DataVersion == marketbar.RawDailyVersion && bar.AdjFactor <= 0 {
						return nil, fmt.Errorf("adjusted backtest unavailable for %s: basic daily data has no adjustment factors", code)
					}
				}
			}
			bars := convertBars(raw[code])
			window.replace(out[code], bars)
			out[code] = bars
			converted += int64(len(out[code]))
		}
		replaymetrics.Max(ctx, "ordinary_window_peak", int64(window.live))
		replaymetrics.Add(ctx, "ordinary_rows", converted)
		if end == len(req.StockCodes) {
			return out, nil
		}
	}
}

func convertBars(bars []*marketbar.MarketBar) []dommarket.Bar {
	out := make([]dommarket.Bar, len(bars))
	for i, b := range bars {
		out[i] = dommarket.Bar{
			StockCode: b.StockCode,
			TradeDate: b.TradeDate,
			Open:      b.Open,
			High:      b.High,
			Low:       b.Low,
			Close:     b.Close,
			Volume:    b.Volume,
			Amount:    b.Amount,
		}
	}
	return out
}

// TradingDays implements marketdata.Provider.
func (a *FromMarketService) TradingDays(ctx context.Context, req dommarket.CalendarRequest) ([]time.Time, error) {
	rng := toMarketRange(req.Range)
	res, err := a.svc.GetCalendar(ctx, appMarket.CalendarQuery{Range: rng})
	if err != nil {
		return nil, err
	}
	if res == nil {
		return nil, nil
	}
	days := make([]time.Time, 0, len(res.Days))
	for _, d := range res.Days {
		if !d.IsOpen {
			continue
		}
		days = append(days, d.TradeDate)
	}
	return days, nil
}

func toMarketRange(r valueobject.DateRange) marketVO.DateRange {
	return marketVO.DateRange{Start: r.Start, End: r.End}
}
