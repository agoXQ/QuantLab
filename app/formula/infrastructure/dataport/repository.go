package dataport

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	domainEval "github.com/agoXQ/QuantLab/app/formula/domain/evaluator"
	"github.com/agoXQ/QuantLab/app/formula/domain/series"

	domainAdj "github.com/agoXQ/QuantLab/app/market/domain/adjustment"
	"github.com/agoXQ/QuantLab/app/market/domain/dataversion"
	"github.com/agoXQ/QuantLab/app/market/domain/factor"
	"github.com/agoXQ/QuantLab/app/market/domain/financial"
	"github.com/agoXQ/QuantLab/app/market/domain/marketbar"
	"github.com/agoXQ/QuantLab/app/market/domain/security"
	"github.com/agoXQ/QuantLab/app/market/domain/valueobject"
)

// RepositoryDataPort is the in-process DataPort that reads directly from the
// Market Data domain repositories.
//
// It is the recommended adapter while QuantLab runs as a single binary
// (Roadmap, Phase 1: Monolith first). When the formula service is split off
// into its own process, swap this for the gRPC-backed adapter without
// touching the evaluator or the application layer.
type RepositoryDataPort struct {
	bars          marketbar.Repository
	securities    security.Repository
	financials    financial.Repository
	factors       factor.Repository
	versions      dataversion.Repository
	adjuster      domainAdj.Adjuster
	dailyFieldsDB *sql.DB
	replayReader  PublishedReader

	// Adjustment defaults to AdjustmentPre to match the Market Data service
	// default; callers can override per RepositoryDataPort instance.
	adjustment valueobject.Adjustment

	// LookbackPadding is added to req.LookbackBars when calling the bar
	// repository, so the rolling-window indicators inside the evaluator have
	// room to warm up. 30 trading days covers the majority of MVP MAs.
	lookbackPadding int
}

type batchBarRepository interface {
	RangeBatch(ctx context.Context, query marketbar.BatchRangeQuery) (map[string][]*marketbar.MarketBar, error)
}

// RepositoryConfig configures a RepositoryDataPort.
//
// Adjuster is optional; when nil, raw bars are returned (which only matters
// for backtests that explicitly want unadjusted prices).
type RepositoryConfig struct {
	Bars          marketbar.Repository
	Securities    security.Repository
	Financials    financial.Repository
	Factors       factor.Repository
	Versions      dataversion.Repository
	Adjuster      domainAdj.Adjuster
	DailyFieldsDB *sql.DB

	Adjustment      valueobject.Adjustment
	LookbackPadding int
}

// NewRepository builds a RepositoryDataPort. Bars and Factors are required;
// Financials is optional and may be nil for stripped-down deployments.
func NewRepository(c RepositoryConfig) (*RepositoryDataPort, error) {
	if c.Bars == nil {
		return nil, fmt.Errorf("repository data port: bars repository is required")
	}
	if c.Factors == nil {
		return nil, fmt.Errorf("repository data port: factors repository is required")
	}
	adjustment := c.Adjustment
	if adjustment == "" {
		adjustment = valueobject.AdjustmentPre
	}
	padding := c.LookbackPadding
	if padding < 0 {
		padding = 0
	}
	if padding == 0 {
		padding = 30
	}
	return &RepositoryDataPort{
		bars:            c.Bars,
		securities:      c.Securities,
		financials:      c.Financials,
		factors:         c.Factors,
		versions:        c.Versions,
		adjuster:        c.Adjuster,
		dailyFieldsDB:   c.DailyFieldsDB,
		adjustment:      adjustment,
		lookbackPadding: padding,
	}, nil
}

// LoadBars implements domainEval.DataPort.
//
// LoadBars reads one cross-section worth of history. When the backing bar
// repository supports RangeBatch, it uses a single set-based SQL query for the
// whole universe; this is critical for backtests where thousands of stocks are
// evaluated on every trading day.
func (p *RepositoryDataPort) LoadBars(ctx context.Context, req domainEval.BarsRequest) (map[string][]series.Bar, error) {
	if len(req.StockCodes) == 0 {
		return map[string][]series.Bar{}, nil
	}

	period, err := valueobject.ParsePeriod(req.Timeframe)
	if err != nil {
		return nil, err
	}
	rng := p.barsRange(req)
	limit := req.LookbackBars + p.lookbackPadding
	if limit < 60 {
		limit = 60
	}

	if batch, ok := p.bars.(batchBarRepository); ok {
		return p.loadBatchBars(ctx, batch, req.StockCodes, period, rng, limit, req.DataVersion)
	}
	return p.loadBarsIndividually(ctx, req.StockCodes, period, rng, limit, req.DataVersion)
}

func (p *RepositoryDataPort) loadBatchBars(
	ctx context.Context,
	repo batchBarRepository,
	stockCodes []string,
	period valueobject.Period,
	rng valueobject.DateRange,
	limit int,
	version string,
) (map[string][]series.Bar, error) {
	raw, err := repo.RangeBatch(ctx, marketbar.BatchRangeQuery{
		StockCodes:  stockCodes,
		Period:      period,
		Range:       rng,
		DataVersion: version,
		Limit:       limit,
	})
	if err != nil {
		return nil, err
	}
	out := make(map[string][]series.Bar, len(stockCodes))
	for _, code := range stockCodes {
		bars := raw[code]
		if len(bars) == 0 {
			out[code] = nil
			continue
		}
		if p.adjuster != nil && p.adjustment != valueobject.AdjustmentNone {
			adjusted, err := p.adjuster.Apply(ctx, bars, p.adjustment)
			if err != nil {
				return nil, fmt.Errorf("apply adjustment for %s: %w", code, err)
			}
			bars = adjusted
		}
		out[code] = marketBarsToSeries(bars)
	}
	return out, nil
}

func (p *RepositoryDataPort) loadBarsIndividually(
	ctx context.Context,
	stockCodes []string,
	period valueobject.Period,
	rng valueobject.DateRange,
	limit int,
	version string,
) (map[string][]series.Bar, error) {
	out := make(map[string][]series.Bar, len(stockCodes))
	for _, stockCode := range stockCodes {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		bars, err := p.loadStockBars(ctx, stockCode, period, rng, limit, version)
		if err != nil {
			return nil, fmt.Errorf("load bars for %s: %w", stockCode, err)
		}
		out[stockCode] = bars
	}
	return out, nil
}

func (p *RepositoryDataPort) loadStockBars(
	ctx context.Context,
	stockCode string,
	period valueobject.Period,
	rng valueobject.DateRange,
	limit int,
	version string,
) ([]series.Bar, error) {
	rawBars, err := p.bars.Range(ctx, marketbar.RangeQuery{
		StockCode:   stockCode,
		Period:      period,
		Range:       rng,
		DataVersion: version,
		Limit:       limit,
	})
	if err != nil {
		return nil, err
	}
	if len(rawBars) == 0 {
		return nil, nil
	}

	if p.adjuster != nil && p.adjustment != valueobject.AdjustmentNone {
		adjusted, err := p.adjuster.Apply(ctx, rawBars, p.adjustment)
		if err != nil {
			return nil, fmt.Errorf("apply adjustment: %w", err)
		}
		rawBars = adjusted
	}

	return marketBarsToSeries(rawBars), nil
}

func marketBarsToSeries(rawBars []*marketbar.MarketBar) []series.Bar {
	out := make([]series.Bar, len(rawBars))
	for i, b := range rawBars {
		out[i] = series.Bar{
			Timestamp: b.TradeDate,
			Open:      b.Open,
			High:      b.High,
			Low:       b.Low,
			Close:     b.Close,
			Volume:    float64(b.Volume),
			Amount:    b.Amount,
		}
	}
	return out
}

func (p *RepositoryDataPort) barsRange(req domainEval.BarsRequest) valueobject.DateRange {
	end := req.AsOfDate
	if end.IsZero() {
		end = time.Now().UTC()
	}
	if req.LookbackBars <= 0 {
		return valueobject.DateRange{End: end}
	}
	// Pad lookback with weekends/holidays. Trading days per calendar day is
	// ~5/7, so we multiply by 2 and add a few days of safety; the Limit on
	// the SQL query keeps the result bounded.
	calendarDays := (req.LookbackBars+p.lookbackPadding)*2 + 7
	start := end.AddDate(0, 0, -calendarDays)
	return valueobject.DateRange{Start: start, End: end}
}

// loadConcurrency caps the number of parallel repository requests we issue.
// Formula screening can evaluate thousands of stocks; keep this below the
// market DB connection pool while avoiding serial per-stock bar loads.
const loadConcurrency = 16

func (p *RepositoryDataPort) ListSecurities(ctx context.Context, q security.ListQuery) ([]*security.Security, string, error) {
	if p.securities == nil {
		return nil, "", fmt.Errorf("repository data port: securities repository is not configured")
	}
	limit := q.Limit
	if limit <= 0 {
		limit = 500
	}
	if limit > 2000 {
		limit = 2000
	}
	q.Limit = limit
	items, next, err := p.securities.List(ctx, q)
	if err != nil {
		return nil, "", err
	}
	return items, next, nil
}

func (p *RepositoryDataPort) GetSecurity(ctx context.Context, stockCode string) (*security.Security, error) {
	if p.securities == nil {
		return nil, fmt.Errorf("repository data port: securities repository is not configured")
	}
	return p.securities.GetByCode(ctx, stockCode)
}

func (p *RepositoryDataPort) LatestDataVersion(ctx context.Context) (string, error) {
	if p.versions == nil {
		return "", nil
	}
	latest, err := p.versions.Latest(ctx)
	if err != nil {
		return "", err
	}
	if latest == nil {
		return "", nil
	}
	return latest.Version, nil
}

func (p *RepositoryDataPort) HasHistoryStart(ctx context.Context, req domainEval.BarsRequest, code string, first time.Time) bool {
	if req.Timeframe != "day" || p.securities == nil {
		return false
	}
	sec, err := p.GetSecurity(ctx, code)
	return err == nil && sec != nil && !sec.ListingDate.IsZero() && sec.ListingDate.Format(time.DateOnly) == first.Format(time.DateOnly)
}
