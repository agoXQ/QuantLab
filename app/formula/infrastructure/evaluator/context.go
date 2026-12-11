package evaluator

import (
	"context"
	"math"
	"strings"
	"sync"
	"time"

	domainEval "github.com/agoXQ/QuantLab/app/formula/domain/evaluator"
	"github.com/agoXQ/QuantLab/app/formula/domain/series"
)

type runtimeContext struct {
	ctx           context.Context
	dataPort      domainEval.DataPort
	request       domainEval.Request
	functionCache *sharedFunctionCache
}

// stockContext bundles all per-stock data the evaluator needs to walk an AST
// without going back to the data port mid-traversal.
type stockContext struct {
	stockCode string
	bars      []series.Bar
	// Cached series lazily derived from bars.
	open, high, low, close, vol, amount barProjection
	// Latest financial scalars (PE, PB, ROE, ...). Missing keys fall back to
	// NaN at lookup time.
	financials map[string]float64
	// Local user-defined identifiers produced by Assignment statements.
	locals map[string]value
	// fnCache stores pure function results during this stock/formula walk.
	// localsVersion is part of the cache key so reassignment cannot leak stale
	// values into later expressions.
	fnCache       map[string]value
	localsVersion int
	cacheScope    string
	// Runtime dependencies needed by AST-level special forms such as TF.
	runtime *runtimeContext
}

func newStockContext(code string, bars []series.Bar, fins map[string]float64, runtime *runtimeContext) *stockContext {
	c := &stockContext{
		stockCode:  code,
		bars:       bars,
		financials: fins,
		locals:     make(map[string]value),
		fnCache:    make(map[string]value),
		cacheScope: "day",
		runtime:    runtime,
	}
	if fins == nil {
		c.financials = map[string]float64{}
	}
	return c
}

type barProjection struct {
	value series.Series
	// Empty histories are valid cached projections too.
	initialized bool
}

func (p *barProjection) resolve(bars []series.Bar, field func(series.Bar) float64) series.Series {
	if !p.initialized {
		p.value = series.FromBars(bars, field)
		p.initialized = true
	}
	return p.value
}

const evaluatorRuntimeFunctionCacheKey = "quantlab.formula_evaluator.function_cache"

type sharedFunctionCache struct {
	mu     sync.RWMutex
	values map[string]value
}

func newRuntimeContext(ctx context.Context, dataPort domainEval.DataPort, req domainEval.Request) *runtimeContext {
	return &runtimeContext{
		ctx:           ctx,
		dataPort:      dataPort,
		request:       req,
		functionCache: sharedFunctionCacheFromRuntime(req.RuntimeCache),
	}
}

func sharedFunctionCacheFromRuntime(runtime map[string]any) *sharedFunctionCache {
	if runtime == nil {
		return nil
	}
	if cached, ok := runtime[evaluatorRuntimeFunctionCacheKey].(*sharedFunctionCache); ok {
		return cached
	}
	cache := &sharedFunctionCache{values: make(map[string]value)}
	runtime[evaluatorRuntimeFunctionCacheKey] = cache
	return cache
}

func (c *sharedFunctionCache) load(key string) (value, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	v, ok := c.values[key]
	return v, ok
}

func (c *sharedFunctionCache) store(key string, v value) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.values[key] = v
}

// timestamps returns the bar timestamp axis. Used to broadcast scalar
// constants (like financial metrics) into a series-aligned indicator input.
func (c *stockContext) timestamps() []time.Time {
	out := make([]time.Time, len(c.bars))
	for i, b := range c.bars {
		out[i] = b.Timestamp
	}
	return out
}

// resolveBuiltinSeries returns the canonical OHLCV series matching the given
// identifier name (case-insensitive). The boolean reports whether name is a
// known market data identifier.
func (c *stockContext) resolveBuiltinSeries(name string) (series.Series, bool) {
	switch strings.ToUpper(name) {
	case "OPEN", "O":
		return c.open.resolve(c.bars, func(b series.Bar) float64 { return b.Open }), true
	case "HIGH", "H":
		return c.high.resolve(c.bars, func(b series.Bar) float64 { return b.High }), true
	case "LOW", "L":
		return c.low.resolve(c.bars, func(b series.Bar) float64 { return b.Low }), true
	case "CLOSE", "C":
		return c.close.resolve(c.bars, func(b series.Bar) float64 { return b.Close }), true
	case "VOL", "VOLUME", "V":
		return c.vol.resolve(c.bars, func(b series.Bar) float64 { return b.Volume }), true
	case "AMOUNT":
		return c.amount.resolve(c.bars, func(b series.Bar) float64 { return b.Amount }), true
	default:
		return series.Series{}, false
	}
}

// resolveFinancial returns a scalar financial metric. NaN is returned when
// the metric is unknown so the evaluator can still produce a result instead
// of failing the whole universe.
func (c *stockContext) resolveDailyField(name string) series.Series {
	return series.FromBars(c.bars, func(bar series.Bar) float64 {
		v, ok := bar.DailyFields[name]
		if !ok {
			return math.NaN()
		}
		return v
	})
}

func (c *stockContext) resolveFinancial(name string) (float64, bool) {
	if v, ok := c.financials[strings.ToUpper(name)]; ok {
		return v, true
	}
	if v, ok := c.financials[name]; ok {
		return v, true
	}
	return 0, false
}
