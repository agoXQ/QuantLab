// Package strategy contains StrategyExecutor adapters bridging Backtest to
// the Formula Engine. The default adapter wraps the in-process
// formula.EvaluatorService; a future adapter will wrap a gRPC client when
// Formula and Backtest live in separate processes.
package strategy

import (
	"context"
	"fmt"
	"maps"
	"sort"
	"strings"
	"sync"
	"time"

	domexec "github.com/agoXQ/QuantLab/app/backtest/domain/executor"
	dommarket "github.com/agoXQ/QuantLab/app/backtest/domain/marketdata"
	appFormula "github.com/agoXQ/QuantLab/app/formula/application/formula"
	domainCompiler "github.com/agoXQ/QuantLab/app/formula/domain/compiler"
	domainEval "github.com/agoXQ/QuantLab/app/formula/domain/evaluator"
	"github.com/agoXQ/QuantLab/app/formula/domain/series"
	"github.com/agoXQ/QuantLab/app/market/domain/accountdata"
	"github.com/agoXQ/QuantLab/pkg/replaydata"
	"github.com/agoXQ/QuantLab/pkg/replaymetrics"
)

// FormulaExecutor wraps formula.EvaluatorService and a DataPort. The
// DataPort is request-injected by the Formula Service via context, but
// Backtest does not want to leak that detail; the adapter takes the port
// once at construction and passes it through on every call.
type FormulaExecutor struct {
	svc      appFormula.EvaluatorService
	dataPort domainEval.DataPort
}

// NewFormulaExecutor wires the adapter. dataPort must not be nil.
func NewFormulaExecutor(svc appFormula.EvaluatorService, dataPort domainEval.DataPort) *FormulaExecutor {
	return &FormulaExecutor{svc: svc, dataPort: dataPort}
}

// Execute implements executor.StrategyExecutor.
func (f *FormulaExecutor) Execute(ctx context.Context, req domexec.Request) (*domexec.Result, error) {
	if f.svc == nil || f.dataPort == nil {
		return nil, fmt.Errorf("strategy: formula executor not configured")
	}
	dataPort := f.dataPort
	cache := formulaRuntimeCache(req.RuntimeCache)
	if req.Archived || len(req.Bars) > 0 {
		fallback := f.dataPort
		if req.Archived {
			fallback = nil
		}
		var fixed *accountdata.Data
		var account domainEval.AccountDataPort
		if snap := replaydata.Get(ctx); snap != nil && snap.Extended != nil && snap.Extended.Grant > 0 {
			if req.OwnerID != snap.Extended.Owner || req.AccountSnapshotID != fmt.Sprint(snap.Extended.Grant) {
				return nil, accountdata.ErrAccess
			}
			account, _ = f.dataPort.(domainEval.AccountDataPort)
			if account == nil {
				return nil, accountdata.ErrAccess
			}
			x := snap.Extended
			if x.AccountMode != "" {
				if x.AccountMode != replaydata.FixedAccountMode {
					return nil, accountdata.ErrAccess
				}
				var err error
				fixed, err = f.loadFixed(ctx, x)
				if err != nil {
					return nil, err
				}
			}
			cache = nil
			req.RuntimeCache = nil
		}
		dataPort = replayDataPort{
			runtime: req.RuntimeCache, scope: meanScope{
				requireSessionBar: req.Archived && req.RequireSessionBar,
				owner:             req.OwnerID, profile: req.FormulaProfile, asOf: req.AsOfDate, version: req.DataVersion,
				daily: req.DailySnapshotID, account: req.AccountSnapshotID, revision: req.IndicatorRevision,
				cutoff: req.IndicatorRevisionAt, archived: req.Archived, proof: replaydata.Get(ctx),
			},
			requireSessionBar: req.Archived && req.RequireSessionBar, fixed: fixed, account: account, snapshot: replaydata.Get(ctx), archived: req.Archived, bars: req.Bars, fallback: fallback, cache: cache}
	} else if cache != nil {
		dataPort = cachingDataPort{inner: f.dataPort, cache: cache}
	}
	res, err := f.svc.Evaluate(ctx, appFormula.EvaluateRequest{
		OwnerID:             req.OwnerID,
		IndicatorRevisionAt: req.IndicatorRevisionAt,
		IndicatorRevision:   req.IndicatorRevision,
		Formula:             req.Formula,
		FormulaProfile:      req.FormulaProfile,
		DailySnapshotID:     req.DailySnapshotID,
		AccountSnapshotID:   req.AccountSnapshotID,

		Universe:     req.Universe,
		AsOfDate:     req.AsOfDate,
		LookbackBars: req.LookbackBars,
		DataVersion:  req.DataVersion,
		DataPort:     dataPort,
		RuntimeCache: req.RuntimeCache,
	})
	if err != nil {
		return nil, err
	}
	return mapResult(res.Result), nil
}

type fixedReader interface {
	FixedAccount(context.Context, int64, int64, bool) (*accountdata.Data, error)
}
type fixedKey struct{ owner, revision int64 }

// A cached payload never substitutes for an active grant.
func (f *FormulaExecutor) loadFixed(ctx context.Context, x *replaydata.Extended) (*accountdata.Data, error) {
	reader, ok := f.dataPort.(fixedReader)
	if !ok {
		return nil, accountdata.ErrAccess
	}
	cache, _ := replaydata.Attempt(ctx)
	if cache == nil {
		return nil, accountdata.ErrAccess
	}
	key := fixedKey{x.Owner, x.Grant}
	once, existing := cache.LoadOrStore(key, sync.OnceValues(func() (*accountdata.Data, error) {
		data, err := reader.FixedAccount(ctx, x.Owner, x.Grant, true)
		if err != nil || data == nil {
			return nil, accountdata.ErrAccess
		}
		return data, nil
	}))
	if existing {
		if _, err := reader.FixedAccount(ctx, x.Owner, x.Grant, false); err != nil {
			return nil, err
		}
	}
	return once.(func() (*accountdata.Data, error))()
}

func (p replayDataPort) FixedAccountData() *accountdata.Data { return p.fixed }

type replayDataPort struct {
	runtime           map[string]any
	scope             meanScope
	requireSessionBar bool
	fixed             *accountdata.Data
	account           domainEval.AccountDataPort
	snapshot          *replaydata.Snapshot
	archived          bool
	bars              map[string][]dommarket.Bar
	fallback          domainEval.DataPort
	cache             *executionCache
}

func (p replayDataPort) LoadBars(ctx context.Context, req domainEval.BarsRequest) (map[string][]series.Bar, error) {
	if req.Timeframe != "" && req.Timeframe != "day" {
		if p.archived {
			return nil, fmt.Errorf("archived replay has no %s bars", req.Timeframe)
		}
		if p.fallback != nil {
			return p.cachedFallback().LoadBars(ctx, req)
		}
		return emptyFormulaBars(req.StockCodes), nil
	}
	if p.cache != nil {
		key := barsCacheKey(req)
		if cached, ok := p.cache.loadBars(key); ok {
			return cached, nil
		}
		out := p.loadReplayBars(ctx, req)
		p.cache.storeBars(key, out)
		return out, nil
	}
	return p.loadReplayBars(ctx, req), nil
}

func (p replayDataPort) loadReplayBars(ctx context.Context, req domainEval.BarsRequest) map[string][]series.Bar {
	out := make(map[string][]series.Bar, len(req.StockCodes))
	type window struct{ start, end int }
	windows := make([]window, len(req.StockCodes))
	total := 0
	for i, code := range req.StockCodes {
		bars := p.bars[code]
		if replaydata.Filters(ctx) != nil {
			end := sort.Search(len(bars), func(i int) bool { return bars[i].TradeDate.After(req.AsOfDate) })
			if end == 0 || bars[end-1].Halted || bars[end-1].TradeDate.Format(time.DateOnly) != req.AsOfDate.Format(time.DateOnly) {
				out[code] = nil
				continue
			}
		}
		if len(bars) == 0 {
			out[code] = nil
			continue
		}
		end := sort.Search(len(bars), func(i int) bool { return bars[i].TradeDate.After(req.AsOfDate) })
		// A past quote is history, not a value for an absent decision day.
		// Keep the full universe and the legacy as-of path unchanged.
		if end <= 0 || p.requireSessionBar && !bars[end-1].TradeDate.Equal(req.AsOfDate) {
			out[code] = nil
			continue
		}
		start := 0
		if req.LookbackBars > 0 && end > req.LookbackBars+1 {
			start = end - (req.LookbackBars + 1)
			if replaydata.Filters(ctx) != nil {
				// Halt valuations never displace a real sample from a finite window.
				live := 0
				start = end
				for start > 0 && live < req.LookbackBars {
					start--
					if !bars[start].Halted {
						live++
					}
				}
			}
		}
		windows[i] = window{start, end}
		total += end - start
	}
	// One request owns the buffer. Bound capacity so appending to one
	// symbol cannot overwrite its neighbour or expose later observations.
	buf := make([]series.Bar, total)
	for i, code := range req.StockCodes {
		start, end := windows[i].start, windows[i].end
		if end == 0 {
			continue
		}
		bars := p.bars[code]
		n := end - start
		dst := buf[:n:n]
		buf = buf[n:]
		marketBarsToSeries(dst, bars[start:end])
		if replaydata.Filters(ctx) != nil {
			live := dst[:0]
			for i, b := range dst {
				if !bars[start+i].Halted {
					live = append(live, b)
				}
			}
			dst = live
		}
		out[code] = dst
		if p.snapshot != nil {
			if prefix, ok := p.snapshot.Prefix[code]; ok && start == 0 {
				prior := make([]series.Bar, 0, len(prefix.Bars)+end)
				for _, x := range prefix.Bars {
					d, _ := time.Parse(time.DateOnly, x.Day)
					if d.Before(bars[0].TradeDate) {
						prior = append(prior, series.Bar{Timestamp: d, Open: x.Open, High: x.High, Low: x.Low, Close: x.Close, Volume: x.Volume, Amount: x.Amount})
					}
				}
				out[code] = append(prior, out[code]...)
			}
			daily := p.snapshot.Daily[code]
			if len(daily) == 0 {
				continue
			}
			for i := range out[code] {
				b := &out[code][i]
				if x := daily[b.Timestamp.Format(time.DateOnly)]; x != nil {
					b.DailyFields = x.Values
					b.Industry = x.Industry
					b.PreClose = x.Values["pre_close"]
					b.UpperLimit, b.LimitKnown = x.Values["upper"]
				}
			}
		}
	}
	replaymetrics.Add(ctx, "converted_bars", int64(total))
	return out
}

func emptyFormulaBars(stockCodes []string) map[string][]series.Bar {
	out := make(map[string][]series.Bar, len(stockCodes))
	for _, code := range stockCodes {
		out[code] = nil
	}
	return out
}

func (p replayDataPort) LoadFinancialsLatest(ctx context.Context, req domainEval.FinancialsRequest) (map[string]map[string]float64, error) {
	if p.fallback == nil {
		return map[string]map[string]float64{}, nil
	}
	return p.cachedFallback().LoadFinancialsLatest(ctx, req)
}

func (p replayDataPort) LoadDailyFieldBars(ctx context.Context, req domainEval.BarsRequest) (map[string][]series.Bar, error) {
	// Replay uses the simulation's trade dates and lookback for both price
	// and daily-field formulas.
	return p.LoadBars(ctx, req)
}

func (p replayDataPort) LoadDailyFields(ctx context.Context, asOf time.Time, fields []string, bars map[string][]series.Bar) error {
	if p.snapshot != nil && len(p.snapshot.Daily) > 0 {
		for code, series := range bars {
			daily := p.snapshot.Daily[code]
			if len(daily) == 0 {
				continue
			}
			for i, b := range series {
				if x := daily[b.Timestamp.Format(time.DateOnly)]; x != nil {
					series[i].DailyFields = x.Values
				}
			}
		}
		return nil
	}
	return cachingDataPort{inner: p.fallback}.LoadDailyFields(ctx, asOf, fields, bars)
}

func (p replayDataPort) cachedFallback() domainEval.DataPort {
	if p.cache == nil {
		return p.fallback
	}
	return cachingDataPort{inner: p.fallback, cache: p.cache}
}

type cachingDataPort struct {
	inner domainEval.DataPort
	cache *executionCache
}

func (p cachingDataPort) LoadBars(ctx context.Context, req domainEval.BarsRequest) (map[string][]series.Bar, error) {
	if p.inner == nil {
		return emptyFormulaBars(req.StockCodes), nil
	}
	key := barsCacheKey(req)
	if cached, ok := p.cache.loadBars(key); ok {
		return cached, nil
	}
	out, err := p.inner.LoadBars(ctx, req)
	if err != nil {
		return nil, err
	}
	p.cache.storeBars(key, out)
	return out, nil
}

func (p cachingDataPort) LoadFinancialsLatest(ctx context.Context, req domainEval.FinancialsRequest) (map[string]map[string]float64, error) {
	if p.inner == nil {
		return map[string]map[string]float64{}, nil
	}
	key := financialsCacheKey(req)
	if cached, ok := p.cache.loadFinancials(key); ok {
		return cached, nil
	}
	out, err := p.inner.LoadFinancialsLatest(ctx, req)
	if err != nil {
		return nil, err
	}
	p.cache.storeFinancials(key, out)
	return out, nil
}

func (p cachingDataPort) LoadDailyFieldBars(ctx context.Context, req domainEval.BarsRequest) (map[string][]series.Bar, error) {
	port, ok := p.inner.(domainEval.DailyFieldsPort)
	if !ok {
		return nil, fmt.Errorf("strategy: DaoShare daily data unavailable")
	}
	return port.LoadDailyFieldBars(ctx, req)
}

func (p cachingDataPort) LoadDailyFields(ctx context.Context, asOf time.Time, fields []string, bars map[string][]series.Bar) error {
	port, ok := p.inner.(domainEval.DailyFieldsPort)
	if !ok {
		return fmt.Errorf("strategy: DaoShare daily data unavailable")
	}
	return port.LoadDailyFields(ctx, asOf, fields, bars)
}

func marketBarsToSeries(out []series.Bar, bars []dommarket.Bar) {
	for i, bar := range bars {
		out[i] = series.Bar{
			Timestamp:  bar.TradeDate,
			Industry:   bar.Industry,
			PreClose:   bar.PreClose,
			UpperLimit: bar.UpperLimit,
			LimitKnown: bar.LimitKnown,
			Open:       bar.Open,
			High:       bar.High,
			Low:        bar.Low,
			Close:      bar.Close,
			Volume:     float64(bar.Volume),
			Amount:     bar.Amount,
		}
	}
}

const runtimeCacheKey = "quantlab.formula_executor.execution_cache"

type executionCache struct {
	mu         sync.RWMutex
	bars       map[string]map[string][]series.Bar
	financials map[string]map[string]map[string]float64
}

func newExecutionCache() *executionCache {
	return &executionCache{
		bars:       make(map[string]map[string][]series.Bar),
		financials: make(map[string]map[string]map[string]float64),
	}
}

func formulaRuntimeCache(runtime map[string]any) *executionCache {
	if runtime == nil {
		return nil
	}
	if cached, ok := runtime[runtimeCacheKey].(*executionCache); ok {
		return cached
	}
	cache := newExecutionCache()
	runtime[runtimeCacheKey] = cache
	return cache
}

func (c *executionCache) loadBars(key string) (map[string][]series.Bar, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	out, ok := c.bars[key]
	return out, ok
}

func (c *executionCache) storeBars(key string, value map[string][]series.Bar) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.bars[key] = value
}

func (c *executionCache) loadFinancials(key string) (map[string]map[string]float64, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	out, ok := c.financials[key]
	return out, ok
}

func (c *executionCache) storeFinancials(key string, value map[string]map[string]float64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.financials[key] = value
}

func barsCacheKey(req domainEval.BarsRequest) string {
	parts := []string{
		"bars",
		normalizeCacheTimeframe(req.Timeframe),
		cacheTime(req.AsOfDate),
		fmt.Sprintf("lookback=%d", req.LookbackBars),
		"version=" + req.DataVersion,
		"stocks=" + sortedJoin(req.StockCodes),
	}
	return strings.Join(parts, "|")
}

func financialsCacheKey(req domainEval.FinancialsRequest) string {
	parts := []string{
		"financials",
		cacheTime(req.AsOfDate),
		"version=" + req.DataVersion,
		"stocks=" + sortedJoin(req.StockCodes),
		"metrics=" + sortedJoin(req.Metrics),
	}
	return strings.Join(parts, "|")
}

func normalizeCacheTimeframe(raw string) string {
	if strings.TrimSpace(raw) == "" {
		return "day"
	}
	return strings.ToLower(strings.TrimSpace(raw))
}

func cacheTime(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.UTC().Format(time.RFC3339Nano)
}

func sortedJoin(values []string) string {
	if len(values) == 0 {
		return ""
	}
	cp := append([]string(nil), values...)
	sort.Strings(cp)
	return strings.Join(cp, ",")
}

// mapResult flattens a formula.Result into a stream of executor.Signals.
//
// The mapping rules:
//   - FILTER / SIGNAL: every selected stock becomes a BUY at score 1; the
//     order generator decides weights.
//   - SORT: top-N stocks (decided by the order generator) become BUY with
//     the score attached for ranking-based weighting.
//   - VALUE: stocks with values strictly above zero become BUY; values <=0
//     or NaN become HOLD. This is the simplest mapping that lets a VALUE
//     formula (e.g. CROSS(MA(C,5), MA(C,20))) drive entries; richer
//     mappings can be reintroduced when strategy-service composition lands.
func mapResult(r *domainEval.Result) *domexec.Result {
	out := &domexec.Result{}
	if r == nil {
		return out
	}
	switch r.PlanType {
	case domainCompiler.PlanTypeFilter, domainCompiler.PlanTypeSignal:
		if r.Selection == nil {
			return out
		}
		signals := make([]domexec.Signal, len(r.Selection.StockCodes))
		for i, code := range r.Selection.StockCodes {
			signals[i] = domexec.Signal{StockCode: code, Action: domexec.SignalBuy, Score: 1}
		}
		out.Signals = signals
	case domainCompiler.PlanTypeSort:
		if r.Ranking == nil {
			return out
		}
		signals := make([]domexec.Signal, len(r.Ranking.StockCodes))
		for i, code := range r.Ranking.StockCodes {
			signals[i] = domexec.Signal{StockCode: code, Action: domexec.SignalBuy, Score: r.Ranking.Scores[i]}
		}
		out.Signals = signals
	case domainCompiler.PlanTypeValue:
		if r.Values == nil {
			return out
		}
		signals := make([]domexec.Signal, 0, len(r.Values.StockCodes))
		for i, code := range r.Values.StockCodes {
			v := r.Values.Values[i]
			action := domexec.SignalHold
			if v > 0 {
				action = domexec.SignalBuy
			}
			signals = append(signals, domexec.Signal{StockCode: code, Action: action, Score: v})
		}
		out.Signals = signals
	}
	return out
}

func (p replayDataPort) HasHistoryStart(ctx context.Context, req domainEval.BarsRequest, code string, first time.Time) bool {
	if data := replaydata.Get(ctx); data != nil && len(data.HistoryStart) > 0 {
		return data.Version == req.DataVersion && data.HistoryStart[code] == first.Format(time.DateOnly)
	}
	if p.archived {
		return false
	}
	provider, ok := p.fallback.(domainEval.HistoryStartPort)
	return ok && provider.HasHistoryStart(ctx, req, code, first)
}

func (p replayDataPort) LoadSecurityNames(ctx context.Context, asOf time.Time, keys []domainEval.SecurityNameKey) (map[domainEval.SecurityNameKey]string, error) {
	if p.snapshot != nil && p.snapshot.Extended != nil {
		out := map[domainEval.SecurityNameKey]string{}
		for _, k := range keys {
			if v := p.snapshot.Extended.Names[k.Day.Format(time.DateOnly)][k.Code]; v != "" {
				out[k] = v
			}
		}
		return out, nil
	}
	return cachingDataPort{inner: p.fallback}.LoadSecurityNames(ctx, asOf, keys)
}

func (p cachingDataPort) LoadSecurityNames(ctx context.Context, asOf time.Time, keys []domainEval.SecurityNameKey) (map[domainEval.SecurityNameKey]string, error) {
	port, ok := p.inner.(domainEval.SecurityNamesPort)
	if !ok {
		return nil, nil
	}
	return port.LoadSecurityNames(ctx, asOf, keys)
}

func (p replayDataPort) LoadBlockDays(ctx context.Context, asOf time.Time, query domainEval.BlockQuery) (map[time.Time]*domainEval.BlockDay, error) {
	if p.snapshot != nil {
		days := map[time.Time]*domainEval.BlockDay{}
		for _, d := range query.Days {
			day := d.Format(time.DateOnly)
			b := &domainEval.BlockDay{Industries: map[string]domainEval.IndustryMembership{}, Total: p.snapshot.Market[day]}
			if x := p.snapshot.Extended; x != nil && x.Blocks[day] != nil {
				copyDay := *x.Blocks[day]
				copyDay.Total = b.Total
				copyDay.Industries = maps.Clone(copyDay.Industries)
				if copyDay.Industries == nil {
					copyDay.Industries = map[string]domainEval.IndustryMembership{}
				}
				b = &copyDay
			}
			if up, ok := b.Total["previous"]; ok {
				b.PreviousUp = &up
			}
			for _, code := range query.Codes {
				if x := p.snapshot.Daily[code][day]; x != nil {
					b.Industries[code] = domainEval.IndustryMembership{Names: [3]string{x.Level1, "", x.Level3}}
				}
			}
			days[d] = b
		}
		return days, nil
	}
	return cachingDataPort{inner: p.fallback}.LoadBlockDays(ctx, asOf, query)
}

func (p cachingDataPort) LoadBlockDays(ctx context.Context, asOf time.Time, query domainEval.BlockQuery) (map[time.Time]*domainEval.BlockDay, error) {
	port, ok := p.inner.(domainEval.BlockDataPort)
	if !ok {
		return nil, nil
	}
	return port.LoadBlockDays(ctx, asOf, query)
}

func (p replayDataPort) LoadCrossBars(ctx context.Context, req domainEval.BarsRequest) (map[string][]series.Bar, error) {
	out := p.loadReplayBars(ctx, req)
	var external []string
	for _, code := range req.StockCodes {
		if p.snapshot != nil && p.snapshot.Cross[code] != nil {
			src := p.snapshot.Cross[code]
			end := sort.Search(len(src), func(i int) bool { return src[i].Day > req.AsOfDate.Format(time.DateOnly) })
			out[code] = nil
			for _, x := range src[:end] {
				d, err := time.Parse(time.DateOnly, x.Day)
				if err != nil {
					return nil, err
				}
				out[code] = append(out[code], series.Bar{Timestamp: d, Open: x.Open, High: x.High, Low: x.Low, Close: x.Close, Volume: x.Volume, Amount: x.Amount})
			}
			continue
		}
		if _, replayed := p.bars[code]; !replayed {
			external = append(external, code)
		}
	}
	if len(external) > 0 && p.archived {
		return nil, fmt.Errorf("cross-security bars missing from original archive")
	}
	if len(external) == 0 || p.fallback == nil {
		return out, nil
	}
	req.StockCodes = external
	additional, err := cachingDataPort{inner: p.fallback}.LoadCrossBars(ctx, req)
	if err != nil {
		return nil, err
	}
	for code, bars := range additional {
		out[code] = bars
	}
	return out, nil
}

func (p cachingDataPort) LoadCrossBars(ctx context.Context, req domainEval.BarsRequest) (map[string][]series.Bar, error) {
	if port, ok := p.inner.(domainEval.CrossBarsPort); ok {
		return port.LoadCrossBars(ctx, req)
	}
	return p.LoadBars(ctx, req)
}

func (p replayDataPort) LoadCrossFields(ctx context.Context, asOf time.Time, points []domainEval.CrossFieldPoint, fields []string) (map[domainEval.CrossFieldPoint]map[string]float64, error) {
	if p.snapshot != nil && p.snapshot.Extended != nil {
		out := map[domainEval.CrossFieldPoint]map[string]float64{}
		for _, pt := range points {
			if pt.Date <= asOf.Format(time.DateOnly) {
				out[pt] = p.snapshot.Extended.CrossFields[pt.Date][pt.Code]
			}
		}
		return out, nil
	}
	return cachingDataPort{inner: p.fallback}.LoadCrossFields(ctx, asOf, points, fields)
}

func (p cachingDataPort) LoadCrossFields(ctx context.Context, asOf time.Time, points []domainEval.CrossFieldPoint, fields []string) (map[domainEval.CrossFieldPoint]map[string]float64, error) {
	if port, ok := p.inner.(domainEval.CrossFieldsPort); ok {
		return port.LoadCrossFields(ctx, asOf, points, fields)
	}
	return nil, nil
}

func (p replayDataPort) LoadCompanyData(ctx context.Context, asOf time.Time, query domainEval.CompanyQuery) (*domainEval.CompanyData, error) {
	if p.snapshot != nil && (query.Factors || p.snapshot.Extended != nil) {
		data := &domainEval.CompanyData{Factors: map[domainEval.CompanyPoint]float64{}}
		if x := p.snapshot.Extended; x != nil {
			if x.Events != nil {
				data.Calendar = x.Events.Calendar
				data.Events = x.Events.Events
				data.AnchorCutoff = x.Events.AnchorCutoff
				data.EventStart = x.Events.EventStart
				data.Aliases = x.Events.Aliases
				data.Factors = map[domainEval.CompanyPoint]float64{}
			}
			data.Reports = map[domainEval.CompanyPoint]string{}
			for _, pt := range query.Points {
				if v := x.Reports[pt.Day.Format(time.DateOnly)][pt.Code]; v != "" {
					data.Reports[pt] = v
				}
			}
		}
		for _, pt := range query.Points {
			if x := p.snapshot.Daily[pt.Code][pt.Day.Format(time.DateOnly)]; x != nil {
				data.Factors[pt] = x.Values["factor"]
			}
		}
		return data, nil
	}
	return cachingDataPort{inner: p.fallback}.LoadCompanyData(ctx, asOf, query)
}

func (p cachingDataPort) LoadCompanyData(ctx context.Context, asOf time.Time, query domainEval.CompanyQuery) (*domainEval.CompanyData, error) {
	if port, ok := p.inner.(domainEval.CompanyDataPort); ok {
		return port.LoadCompanyData(ctx, asOf, query)
	}
	return nil, nil
}

func (p replayDataPort) PriceAdjustmentMode() string {
	if p.snapshot != nil && p.snapshot.Adjustment != "" {
		return p.snapshot.Adjustment
	}
	return cachingDataPort{inner: p.fallback}.PriceAdjustmentMode()
}

func (p cachingDataPort) PriceAdjustmentMode() string {
	if port, ok := p.inner.(domainEval.AdjustmentModePort); ok {
		return port.PriceAdjustmentMode()
	}
	return "none"
}

func (p replayDataPort) LoadAccountData(ctx context.Context, owner int64, revision *int64, cutoffs []time.Time) ([]*accountdata.Data, int64, error) {
	if p.account != nil {
		x := p.snapshot.Extended
		if x.Owner != owner || revision == nil || x.Grant != *revision {
			return nil, 0, accountdata.ErrAccess
		}
		return p.account.LoadAccountData(ctx, owner, revision, cutoffs)
	}
	return cachingDataPort{inner: p.fallback}.LoadAccountData(ctx, owner, revision, cutoffs)
}

func (p cachingDataPort) LoadAccountData(ctx context.Context, owner int64, revision *int64, cutoffs []time.Time) ([]*accountdata.Data, int64, error) {
	if port, ok := p.inner.(domainEval.AccountDataPort); ok {
		return port.LoadAccountData(ctx, owner, revision, cutoffs)
	}
	return nil, 0, fmt.Errorf("账户公式数据源未配置")
}

func (p replayDataPort) ResolveAccountCodes(ctx context.Context, codes []string) (map[string]string, error) {
	if p.account != nil {
		return p.snapshot.Extended.Aliases, nil
	}
	return cachingDataPort{inner: p.fallback}.ResolveAccountCodes(ctx, codes)
}

func (p cachingDataPort) ResolveAccountCodes(ctx context.Context, codes []string) (map[string]string, error) {
	if port, ok := p.inner.(domainEval.AccountCodePort); ok {
		return port.ResolveAccountCodes(ctx, codes)
	}
	return nil, nil
}
