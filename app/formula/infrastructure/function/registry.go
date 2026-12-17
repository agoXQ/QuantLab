package function

import (
	"fmt"
	"sort"
	"strings"
	"sync"

	domainFunc "github.com/agoXQ/QuantLab/app/formula/domain/function"
)

// registry implements the domain function.Registry interface.
type registry struct {
	mu        sync.RWMutex
	functions map[string]domainFunc.FunctionDefinition
	byLower   map[string]string // lowercase name -> canonical name
}

// NewRegistry creates a new in-memory function registry and registers all built-in functions.
func NewRegistry() domainFunc.Registry {
	r := &registry{
		functions: make(map[string]domainFunc.FunctionDefinition),
		byLower:   make(map[string]string),
	}
	r.registerBuiltins()
	return r
}

func (r *registry) GetFunction(name string) (domainFunc.FunctionDefinition, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	canonical, ok := r.byLower[strings.ToLower(name)]
	if !ok {
		return domainFunc.FunctionDefinition{}, false
	}
	def, ok := r.functions[canonical]
	return def, ok
}

func (r *registry) ListFunctions() []domainFunc.FunctionDefinition {
	r.mu.RLock()
	defer r.mu.RUnlock()

	defs := make([]domainFunc.FunctionDefinition, 0, len(r.functions))
	for _, def := range r.functions {
		defs = append(defs, def)
	}
	sort.SliceStable(defs, func(i, j int) bool {
		leftRank := domainFunc.CategoryRank(defs[i].Category)
		rightRank := domainFunc.CategoryRank(defs[j].Category)
		if leftRank != rightRank {
			return leftRank < rightRank
		}
		if defs[i].Category != defs[j].Category {
			return defs[i].Category < defs[j].Category
		}
		return defs[i].Name < defs[j].Name
	})
	return defs
}

func (r *registry) RegisterFunction(def domainFunc.FunctionDefinition) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	lower := strings.ToLower(def.Name)
	if _, exists := r.byLower[lower]; exists {
		return fmt.Errorf("function already registered: %s", def.Name)
	}

	r.functions[def.Name] = def
	r.byLower[lower] = def.Name
	return nil
}

func (r *registry) Exists(name string) bool {
	r.mu.RLock()
	defer r.mu.RUnlock()

	_, ok := r.byLower[strings.ToLower(name)]
	return ok
}

func (r *registry) ResolveName(name string) (string, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	canonical, ok := r.byLower[strings.ToLower(name)]
	return canonical, ok
}

func (r *registry) registerBuiltins() {
	builtins := []domainFunc.FunctionDefinition{
		{
			Name: domainFunc.Finance, Category: domainFunc.CategoryFinancial, ReturnType: domainFunc.TypeSeries,
			Description: "日线：1 总股本（股），7 流通股本（股），40 流通市值（元），46 自由流通股本（股）。",
			Args:        []domainFunc.ArgDef{{Name: "code", ArgType: "Number", Required: true}},
		},
		{
			Name: domainFunc.DynaInfo, Category: domainFunc.CategoryMarketData, ReturnType: domainFunc.TypeSeries,
			Description: "26 官方涨停价，27 官方跌停价（未复权）。" + domainFunc.DynaInfoAmountDescription,
			Args:        []domainFunc.ArgDef{{Name: "code", ArgType: "Number", Required: true}},
		},
		// --- Technical Indicators ---
		{
			Name: "MA", Category: domainFunc.CategoryTechnical, ReturnType: domainFunc.TypeSeries,
			Description: "Moving average: MA(series, period)",
			Args: []domainFunc.ArgDef{
				{Name: "series", ArgType: "Series", Required: true},
				{Name: "period", ArgType: "Number", Required: true},
			},
		},
		{
			Name: "EMA", Category: domainFunc.CategoryTechnical, ReturnType: domainFunc.TypeSeries,
			Description: "EMA(series, period): seed with the mean of period consecutive valid bars, then alpha=2/(period+1); preserves requested history",
			Args: []domainFunc.ArgDef{
				{Name: "series", ArgType: "Series", Required: true},
				{Name: "period", ArgType: "Number", Required: true},
			},
		},
		{
			Name: "SMA", Category: domainFunc.CategoryTechnical, ReturnType: domainFunc.TypeSeries,
			Description: "SMA(series, period, weight=1): seed with first valid value; 1 <= weight <= period; preserves requested history",
			Args: []domainFunc.ArgDef{
				{Name: "series", ArgType: "Series", Required: true},
				{Name: "period", ArgType: "Number", Required: true},
				{Name: "weight", ArgType: "Number", Required: false},
			},
		},
		{
			Name: "WMA", Category: domainFunc.CategoryTechnical, ReturnType: domainFunc.TypeSeries,
			Description: "Weighted moving average: WMA(series, period)",
			Args: []domainFunc.ArgDef{
				{Name: "series", ArgType: "Series", Required: true},
				{Name: "period", ArgType: "Number", Required: true},
			},
		},
		{
			Name: "STD", Category: domainFunc.CategoryTechnical, ReturnType: domainFunc.TypeSeries,
			Description: "Standard deviation: STD(series, period)",
			Args: []domainFunc.ArgDef{
				{Name: "series", ArgType: "Series", Required: true},
				{Name: "period", ArgType: "Number", Required: true},
			},
		},
		{
			Name: "MACD", Category: domainFunc.CategoryTechnical, ReturnType: domainFunc.TypeSeries,
			Description: "MACD(series, fast, slow, signal) returns DIF = EMA(fast)-EMA(slow), not the histogram; preserves requested history",
			Args: []domainFunc.ArgDef{
				{Name: "series", ArgType: "Series", Required: true},
				{Name: "fast", ArgType: "Number", Required: true},
				{Name: "slow", ArgType: "Number", Required: true},
				{Name: "signal", ArgType: "Number", Required: true},
			},
		},
		{
			Name: "RSI", Category: domainFunc.CategoryTechnical, ReturnType: domainFunc.TypeSeries,
			Description: "RSI(series, period): Wilder smoothing, seeded from period consecutive price changes; flat=50, rising=100, falling=0",
			Args: []domainFunc.ArgDef{
				{Name: "series", ArgType: "Series", Required: true},
				{Name: "period", ArgType: "Number", Required: true},
			},
		},
		{
			Name: "ROC", Category: domainFunc.CategoryTechnical, ReturnType: domainFunc.TypeSeries,
			Description: "Rate of change: ROC(series, period)",
			Args: []domainFunc.ArgDef{
				{Name: "series", ArgType: "Series", Required: true},
				{Name: "period", ArgType: "Number", Required: true},
			},
		},
		{
			Name: "KDJ", Category: domainFunc.CategoryTechnical, ReturnType: domainFunc.TypeSeries,
			Description: "KDJ indicator: KDJ(series, n, m1, m2)",
			Args: []domainFunc.ArgDef{
				{Name: "series", ArgType: "Series", Required: true},
				{Name: "n", ArgType: "Number", Required: true},
				{Name: "m1", ArgType: "Number", Required: true},
				{Name: "m2", ArgType: "Number", Required: true},
			},
		},
		{
			Name: "BOLL", Category: domainFunc.CategoryTechnical, ReturnType: domainFunc.TypeSeries,
			Description: "Bollinger Bands: BOLL(series, n, k)",
			Args: []domainFunc.ArgDef{
				{Name: "series", ArgType: "Series", Required: true},
				{Name: "n", ArgType: "Number", Required: true},
				{Name: "k", ArgType: "Number", Required: true},
			},
		},
		{
			Name: "ATR", Category: domainFunc.CategoryTechnical, ReturnType: domainFunc.TypeSeries,
			Description: "ATR(high, low, close, period): Wilder smoothing seeded by the mean of period true ranges; first bar requires previous close",
			Args: []domainFunc.ArgDef{
				{Name: "high", ArgType: "Series", Required: true},
				{Name: "low", ArgType: "Series", Required: true},
				{Name: "close", ArgType: "Series", Required: true},
				{Name: "period", ArgType: "Number", Required: true},
			},
		},
		{
			Name: "CCI", Category: domainFunc.CategoryTechnical, ReturnType: domainFunc.TypeSeries,
			Description: "Commodity Channel Index: CCI(high, low, close, period)",
			Args: []domainFunc.ArgDef{
				{Name: "high", ArgType: "Series", Required: true},
				{Name: "low", ArgType: "Series", Required: true},
				{Name: "close", ArgType: "Series", Required: true},
				{Name: "period", ArgType: "Number", Required: true},
			},
		},
		{
			Name: "WR", Category: domainFunc.CategoryTechnical, ReturnType: domainFunc.TypeSeries,
			Description: "Williams %R: WR(high, low, close, period)",
			Args: []domainFunc.ArgDef{
				{Name: "high", ArgType: "Series", Required: true},
				{Name: "low", ArgType: "Series", Required: true},
				{Name: "close", ArgType: "Series", Required: true},
				{Name: "period", ArgType: "Number", Required: true},
			},
		},
		{
			Name: "OBV", Category: domainFunc.CategoryTechnical, ReturnType: domainFunc.TypeSeries,
			Description: "On-balance volume: OBV(close, volume)",
			Args: []domainFunc.ArgDef{
				{Name: "close", ArgType: "Series", Required: true},
				{Name: "volume", ArgType: "Series", Required: true},
			},
		},

		// --- Math Functions ---
		{
			Name: "ABS", Category: domainFunc.CategoryMath, ReturnType: domainFunc.TypeSeries,
			Description: "Absolute value: ABS(x)",
			Args: []domainFunc.ArgDef{
				{Name: "x", ArgType: "Series", Required: true},
			},
		},
		{
			Name: "MAX", Category: domainFunc.CategoryMath, ReturnType: domainFunc.TypeSeries,
			Description: "Maximum of two values: MAX(a, b)",
			Args: []domainFunc.ArgDef{
				{Name: "a", ArgType: "Series", Required: true},
				{Name: "b", ArgType: "Series", Required: true},
			},
		},
		{
			Name: "MIN", Category: domainFunc.CategoryMath, ReturnType: domainFunc.TypeSeries,
			Description: "Minimum of two values: MIN(a, b)",
			Args: []domainFunc.ArgDef{
				{Name: "a", ArgType: "Series", Required: true},
				{Name: "b", ArgType: "Series", Required: true},
			},
		},

		// --- Statistical Functions ---
		{
			Name: "SUM", Category: domainFunc.CategoryMath, ReturnType: domainFunc.TypeSeries,
			Description: "Sum over period: SUM(series, n)",
			Args: []domainFunc.ArgDef{
				{Name: "series", ArgType: "Series", Required: true},
				{Name: "n", ArgType: "Number", Required: true},
			},
		},
		{
			Name: "AVG", Category: domainFunc.CategoryMath, ReturnType: domainFunc.TypeSeries,
			Description: "Average over period: AVG(series, n)",
			Args: []domainFunc.ArgDef{
				{Name: "series", ArgType: "Series", Required: true},
				{Name: "n", ArgType: "Number", Required: true},
			},
		},
		{
			Name: "COUNT", Category: domainFunc.CategoryMath, ReturnType: domainFunc.TypeNumber,
			Description: "Count occurrences where condition is true: COUNT(condition, n)",
			Args: []domainFunc.ArgDef{
				{Name: "condition", ArgType: "Boolean", Required: true},
				{Name: "n", ArgType: "Number", Required: true},
			},
		},

		// --- Time Series Functions ---
		{
			Name: "REF", Category: domainFunc.CategoryTimeSeries, ReturnType: domainFunc.TypeSeries,
			Description: "Reference previous value: REF(series, n)",
			Args: []domainFunc.ArgDef{
				{Name: "series", ArgType: "Series", Required: true},
				{Name: "n", ArgType: "Number", Required: true},
			},
		},
		{
			Name: "HHV", Category: domainFunc.CategoryTimeSeries, ReturnType: domainFunc.TypeSeries,
			Description: "Highest high over period: HHV(series, n)",
			Args: []domainFunc.ArgDef{
				{Name: "series", ArgType: "Series", Required: true},
				{Name: "n", ArgType: "Number", Required: true},
			},
		},
		{
			Name: "LLV", Category: domainFunc.CategoryTimeSeries, ReturnType: domainFunc.TypeSeries,
			Description: "Lowest low over period: LLV(series, n)",
			Args: []domainFunc.ArgDef{
				{Name: "series", ArgType: "Series", Required: true},
				{Name: "n", ArgType: "Number", Required: true},
			},
		},
		{
			Name: "HHVBARS", Category: domainFunc.CategoryTimeSeries, ReturnType: domainFunc.TypeNumber,
			Description: "Bars since highest value in window: HHVBARS(series, n)",
			Args: []domainFunc.ArgDef{
				{Name: "series", ArgType: "Series", Required: true},
				{Name: "n", ArgType: "Number", Required: true},
			},
		},
		{
			Name: "LLVBARS", Category: domainFunc.CategoryTimeSeries, ReturnType: domainFunc.TypeNumber,
			Description: "Bars since lowest value in window: LLVBARS(series, n)",
			Args: []domainFunc.ArgDef{
				{Name: "series", ArgType: "Series", Required: true},
				{Name: "n", ArgType: "Number", Required: true},
			},
		},
		{
			Name: "BARSLAST", Category: domainFunc.CategoryTimeSeries, ReturnType: domainFunc.TypeNumber,
			Description: "Bars since condition was true: BARSLAST(condition)",
			Args: []domainFunc.ArgDef{
				{Name: "condition", ArgType: "Boolean", Required: true},
			},
		},
		{
			Name: "TF", Category: domainFunc.CategoryTimeframe, ReturnType: domainFunc.TypeAny,
			Description: `Evaluate expression on another timeframe and project its latest value: TF("5m", expr)`,
			Args: []domainFunc.ArgDef{
				{Name: "timeframe", ArgType: "String", Required: true},
				{Name: "expr", ArgType: "Any", Required: true},
			},
		},
		{
			Name: "LAST_TF", Category: domainFunc.CategoryTimeframe, ReturnType: domainFunc.TypeAny,
			Description: `Evaluate expression on another timeframe and project its latest value: LAST_TF("5m", expr)`,
			Args: []domainFunc.ArgDef{
				{Name: "timeframe", ArgType: "String", Required: true},
				{Name: "expr", ArgType: "Any", Required: true},
			},
		},
		{
			Name: "ANY_TF", Category: domainFunc.CategoryTimeframe, ReturnType: domainFunc.TypeBoolean,
			Description: `True when any sub-bar in the parent bar satisfies condition: ANY_TF("5m", condition)`,
			Args: []domainFunc.ArgDef{
				{Name: "timeframe", ArgType: "String", Required: true},
				{Name: "condition", ArgType: "Any", Required: true},
			},
		},
		{
			Name: "EVERY_TF", Category: domainFunc.CategoryTimeframe, ReturnType: domainFunc.TypeBoolean,
			Description: `True when every sub-bar in the parent bar satisfies condition: EVERY_TF("5m", condition)`,
			Args: []domainFunc.ArgDef{
				{Name: "timeframe", ArgType: "String", Required: true},
				{Name: "condition", ArgType: "Any", Required: true},
			},
		},

		// --- Signal Functions ---
		{
			Name: "CROSS", Category: domainFunc.CategorySignal, ReturnType: domainFunc.TypeSignal,
			Description: "Cross above: CROSS(a, b) - true when a crosses above b",
			Args: []domainFunc.ArgDef{
				{Name: "a", ArgType: "Series", Required: true},
				{Name: "b", ArgType: "Series", Required: true},
			},
		},
		{
			Name: "CROSSDOWN", Category: domainFunc.CategorySignal, ReturnType: domainFunc.TypeSignal,
			Description: "Cross below: CROSSDOWN(a, b) - true when a crosses below b",
			Args: []domainFunc.ArgDef{
				{Name: "a", ArgType: "Series", Required: true},
				{Name: "b", ArgType: "Series", Required: true},
			},
		},
		{
			Name: "LONGCROSS", Category: domainFunc.CategorySignal, ReturnType: domainFunc.TypeSignal,
			Description: "Long cross: LONGCROSS(a, b, n) - a stays above b for n periods",
			Args: []domainFunc.ArgDef{
				{Name: "a", ArgType: "Series", Required: true},
				{Name: "b", ArgType: "Series", Required: true},
				{Name: "n", ArgType: "Number", Required: true},
			},
		},
		{
			Name: "EVERY", Category: domainFunc.CategorySignal, ReturnType: domainFunc.TypeSignal,
			Description: "Every bar true: EVERY(condition, n)",
			Args: []domainFunc.ArgDef{
				{Name: "condition", ArgType: "Boolean", Required: true},
				{Name: "n", ArgType: "Number", Required: true},
			},
		},
		{
			Name: "EXIST", Category: domainFunc.CategorySignal, ReturnType: domainFunc.TypeSignal,
			Description: "Condition exists in window: EXIST(condition, n)",
			Args: []domainFunc.ArgDef{
				{Name: "condition", ArgType: "Boolean", Required: true},
				{Name: "n", ArgType: "Number", Required: true},
			},
		},
		{
			Name: "FILTER", Category: domainFunc.CategorySignal, ReturnType: domainFunc.TypeSignal,
			Description: "Filter signal: FILTER(signal, n) - keep signal for n bars",
			Args: []domainFunc.ArgDef{
				{Name: "signal", ArgType: "Signal", Required: true},
				{Name: "n", ArgType: "Number", Required: true},
			},
		},
	}

	// Expose individual lines with the same parameter contract as their aliases.
	for _, base := range builtins {
		var descriptions map[string]string
		switch base.Name {
		case "MACD":
			descriptions = map[string]string{"MACD_DIF": "Fast EMA minus slow EMA", "MACD_DEA": "EMA of DIF using the signal period", "MACD_HIST": "Histogram: 2 * (DIF - DEA)"}
		case "BOLL":
			descriptions = map[string]string{"BOLL_MID": "Middle band: period mean", "BOLL_UP": "Upper band: mean + k * sample standard deviation", "BOLL_DOWN": "Lower band: mean - k * sample standard deviation"}
		}
		for name, description := range descriptions {
			line := base
			line.Name = name
			line.Description = description
			builtins = append(builtins, line)
		}
	}
	builtins = append(builtins, domainFunc.FunctionDefinition{
		Name: "TR", Category: domainFunc.CategoryTechnical, ReturnType: domainFunc.TypeSeries,
		Description: "TR(high, low, close): max(high-low, abs(high-previous close), abs(low-previous close)); first bar is unknown",
		Args:        []domainFunc.ArgDef{{Name: "high", ArgType: "Series", Required: true}, {Name: "low", ArgType: "Series", Required: true}, {Name: "close", ArgType: "Series", Required: true}},
	})
	builtins = append(builtins, domainFunc.SectionFunctions()...)
	builtins = append(builtins, domainFunc.ReferenceFunctions()...)
	builtins = append(builtins, domainFunc.TDXDailyHistory()...)
	builtins = append(builtins, domainFunc.TDXDailyState()...)
	builtins = append(builtins, domainFunc.TDXDailyControls()...)
	builtins = append(builtins, domainFunc.TDXDailyStrings()...)
	builtins = append(builtins, domainFunc.TDXDailySecurity()...)
	builtins = append(builtins, domainFunc.TDXDailyBlocks()...)
	builtins = append(builtins, domainFunc.TDXDailyCross()...)
	builtins = append(builtins, domainFunc.TDXDailyCompany()...)
	builtins = append(builtins, domainFunc.TDXDailyAccount()...)
	for _, def := range append(builtins, domainFunc.TDXDailyBasic()...) {
		r.functions[def.Name] = def
		r.byLower[strings.ToLower(def.Name)] = def.Name
	}
}
