package evaluator

import (
	"crypto/sha256"
	"fmt"
	"github.com/agoXQ/QuantLab/pkg/replaydata"
	"math"
	"strings"
	"time"

	domainAST "github.com/agoXQ/QuantLab/app/formula/domain/ast"
	domainErrors "github.com/agoXQ/QuantLab/app/formula/domain/errors"
	domainEval "github.com/agoXQ/QuantLab/app/formula/domain/evaluator"
	domainFunc "github.com/agoXQ/QuantLab/app/formula/domain/function"
	domainInd "github.com/agoXQ/QuantLab/app/formula/domain/indicators"
	"github.com/agoXQ/QuantLab/app/formula/domain/series"
	"github.com/agoXQ/QuantLab/pkg/formulaprofile"
	"github.com/agoXQ/QuantLab/pkg/replaymetrics"
)

// evalFunctionCall resolves the function in the indicator library, evaluates
// each argument in turn, then dispatches to the indicator implementation.
//
// All built-in indicators in the library accept domainInd.Arg values; this
// function bridges between AST values and indicator args, applying the
// minimal coercion needed (Number stays Number, Bool stays Bool, Series stays
// Series). Indicators broadcast scalars internally where it makes sense.
func (e *evaluator) evalFunctionCall(c *stockContext, call *domainAST.FunctionCall) (value, error) {
	if domainFunc.IsSection(strings.ToUpper(call.Name)) {
		vals, ok := c.sections[call]
		if !ok {
			return value{}, fmt.Errorf("CONTEXT_NOT_ALLOWED: nested section")
		}
		return numberValue(vals[c.stockCode]), nil
	}
	if domainFunc.IsReference(call.Name) {
		return evalReference(c, call)
	}
	tdx := c.runtime != nil && formulaprofile.FromContext(c.runtime.ctx) == formulaprofile.TDXDailyV1
	if tdx && domainFunc.IsTDXControl(call.Name) {
		return e.evalTDXControl(c, call)
	}
	cacheKey := functionCacheKey(c, call)
	if cacheKey == c.firstKey {
		return c.useCachedFunction(c.firstCall), nil
	}
	if cached, ok := c.fnCache[cacheKey]; ok {
		return c.useCachedFunction(cached), nil
	}
	coverageSensitive := tdx && (domainFunc.NeedsTDXHistoryStart(call.Name) || domainFunc.TDXStateRequiresHistory(call.Name))
	sharedKey, canShare := sharedFunctionCacheKey(c, call)
	if canShare {
		if cached, ok := c.runtime.functionCache.load(sharedKey); ok {
			c.cacheFunction(cacheKey, cached)
			return c.useCachedFunction(cached), nil
		}
	}

	historyBefore, conversionsBefore := c.historyWarnings, c.conversionWarnings
	finish := func(v value, err error) (value, error) {
		if err == nil {
			entry := cachedFunction{
				value: v, historyInsufficient: c.historyWarnings > historyBefore,
				conversionFailed: c.conversionWarnings > conversionsBefore,
			}
			c.cacheFunction(cacheKey, entry)
			if canShare {
				c.runtime.functionCache.store(sharedKey, entry)
			}
		}
		return v, err
	}
	if isTimeframeFunction(call.Name) {
		return finish(e.evalTimeframeCall(c, call))
	}
	if tdx && domainFunc.IsTDXAccount(call.Name) {
		return finish(e.evalAccount(c, call))
	}
	if def, ok := domainFunc.TDXCompany(call.Name); tdx && ok {
		return finish(e.evalCompany(c, call, def))
	}
	if _, ok := domainFunc.TDXCross(call.Name); tdx && ok {
		return finish(e.evalCross(c, call))
	}
	if def, ok := domainFunc.TDXBlock(call.Name); tdx && ok {
		return finish(e.evalBlock(c, call, def))
	}
	if tdx && domainFunc.IsTDXSecurity(call.Name) {
		return finish(e.evalSecurity(c, call))
	}
	if arity, ok := domainFunc.TDXStringArity(call.Name); tdx && ok {
		return finish(e.evalTDXString(c, call, arity))
	}

	name := call.Name
	switch name {
	case "AMO":
		s, _ := c.resolveBuiltinSeries("AMOUNT")
		return seriesValue(s), nil
	case "DATE":
		return seriesValue(c.tradeDateSeries()), nil
	}
	if tdx && (name == "LONGCROSS" || name == "EMA" || name == "FILTER" || domainFunc.TDXZeroWindow(name)) {
		name = "TDX_" + name
	}
	fn, ok := e.indicators.Get(name)
	if !ok {
		return value{}, domainErrors.NewError(domainErrors.ErrUnknownFunction,
			fmt.Sprintf("evaluator: unknown function %s", call.Name))
	}

	args := make([]domainInd.Arg, len(call.Args))
	hasSeries := false
	for i, raw := range call.Args {
		v, err := e.evalNode(c, raw)
		if err != nil {
			return value{}, err
		}
		if tdx && i == 0 && len(call.Args) == 2 && v.kind == valueKindString && (call.Name == "REF" || call.Name == "REFV") {
			return finish(e.evalStringReference(c, call, v))
		}
		switch v.kind {
		case valueKindUnknown:
			args[i] = domainInd.NumberArg(v.asNumber())
		case valueKindNumber:
			args[i] = domainInd.NumberArg(v.num)
		case valueKindBool:
			hasSeries = true
			// A constant condition still has one observation per loaded bar.
			numeric := 0.0
			if v.bul {
				numeric = 1
			}
			args[i] = domainInd.SeriesArg(series.Repeat(c.timestamps(), numeric))
		case valueKindSeries:
			hasSeries = true
			args[i] = domainInd.SeriesArg(v.ser)
		default:
			return value{}, domainErrors.NewError(domainErrors.ErrTypeError,
				fmt.Sprintf("evaluator: %s arg %d has unknown kind", call.Name, i+1))
		}
	}

	_, stateFunction := domainFunc.TDXDailyStateType(name)
	if (stateFunction || domainFunc.IsTDXDailyBasic(name) || name == "TDX_LONGCROSS") &&
		name != "SAR" && name != "SARTURN" && !hasSeries && len(args) > 0 && len(c.bars) > 0 {
		args[0] = domainInd.SeriesArg(series.Repeat(c.timestamps(), args[0].Number))
	}
	if tdx && (name == "REF" || name == "REFV") && !hasSeries && len(args) == 2 {
		args[0] = domainInd.SeriesArg(series.Repeat(c.timestamps(), args[0].Number))
	}
	if name == "SAR" || name == "SARTURN" {
		high, _ := c.resolveBuiltinSeries("HIGH")
		low, _ := c.resolveBuiltinSeries("LOW")
		args = append([]domainInd.Arg{domainInd.SeriesArg(high), domainInd.SeriesArg(low)}, args...)
	}
	if coverageSensitive && len(args) > 0 {
		args[0].HistoryStart = c.requireHistoryStart
	}
	if name == "TFILT" && c.runtime != nil && len(args) == 5 && args[3].Kind == domainInd.ArgKindNumber && args[3].Number > float64(domainFunc.TDExchangeDate(c.runtime.request.AsOfDate)) {
		// An empty interval suppresses samples until the specified end is visible.
		args[1] = domainInd.NumberArg(args[3].Number + 1)
	}
	switch name {
	case "TDX_EMA", "EXPMA", "MEMA", "TMA", "DMA", "AMA":
		if cache, rule := replaydata.Attempt(c.runtime.ctx); cache != nil && rule != "" && len(args) > 0 {
			key := [5]string{"smooth", c.runtime.request.DataVersion, c.stockCode, rule, functionCacheKey(c, call)}
			checkpoint, _ := cache.LoadOrStore(key, new(domainInd.SmoothCursor))
			args[0].Smooth = checkpoint.(*domainInd.SmoothCursor)
		}
	}
	if name == "TDX_FILTER" && len(args) == 2 && replaydata.Filters(c.runtime.ctx) != nil {
		run := replaydata.Filters(c.runtime.ctx)
		_, rule := replaydata.Attempt(c.runtime.ctx)
		n := args[1].Number
		if args[1].Kind != domainInd.ArgKindNumber || n < 0 || n >= float64(math.MaxInt) || math.Trunc(n) != n {
			return value{}, fmt.Errorf("FILTER: N must be a nonnegative integer")
		}
		input := args[0].Series
		if args[0].Kind == domainInd.ArgKindNumber {
			input = series.Repeat(c.timestamps(), args[0].Number)
		}
		if input.Empty() {
			return finish(seriesValue(input), nil)
		}
		key := fmt.Sprintf("%s:%x", c.stockCode, sha256.Sum256([]byte(rule+"\\x00"+cacheKey)))
		req := c.runtime.request
		values, err := run.Evaluate(key, req.AsOfDate.Format(time.DateOnly), int(n), input.Last(), input.Timestamps(), req.LookbackBars+1)
		if err != nil {
			return value{}, err
		}
		result, err := input.WithValues(values)
		return finish(seriesValue(result), err)
	}
	if name == "TDX_FILTER" && len(args) > 0 {
		if cache, rule := replaydata.Attempt(c.runtime.ctx); cache != nil && rule != "" {
			key := [4]string{c.runtime.request.DataVersion, c.stockCode, rule, functionCacheKey(c, call)}
			cursor, _ := cache.LoadOrStore(key, new(domainInd.FilterCursor))
			args[0].Filter = cursor.(*domainInd.FilterCursor)
		}
	}
	out, err := fn(args)
	if err != nil {
		// Indicator-side errors (bad arg count, period type) map to the same
		// invalid-argument code the validator uses, so callers can rely on a
		// stable error code regardless of where validation falls through.
		return value{}, domainErrors.NewError(domainErrors.ErrInvalidArgCount,
			fmt.Sprintf("evaluator: %s: %s", strings.ToUpper(call.Name), err.Error()))
	}
	if c.runtime != nil && strings.EqualFold(name, "MA") {
		replaymetrics.Add(c.runtime.ctx, "ma_points", int64(out.Len()))
	}
	return finish(seriesValue(out), nil)
}

func functionCacheKey(c *stockContext, call *domainAST.FunctionCall) string {
	return fmt.Sprintf("%s|%d|%s", c.cacheScope, c.localsVersion, call.String())
}

func sharedFunctionCacheKey(c *stockContext, call *domainAST.FunctionCall) (string, bool) {
	if c.runtime == nil || replaydata.Filters(c.runtime.ctx) != nil || c.runtime.functionCache == nil || c.localsVersion != 0 {
		return "", false
	}
	req := c.runtime.request
	visibility, _ := domainEval.DailyCutoff(c.runtime.ctx)
	adjustment := ""
	if c.company != nil {
		adjustment = c.company.mode
	}
	parts := []string{
		"fn",
		"stock=" + c.stockCode,
		"scope=" + c.cacheScope,
		"profile=" + string(formulaprofile.FromContext(c.runtime.ctx)),
		"asof=" + cacheTime(req.AsOfDate),
		"visibility=" + cacheTime(visibility),
		"adjustment=" + adjustment,
		fmt.Sprintf("lookback=%d", req.LookbackBars),
		"version=" + req.DataVersion,
		"daily_snapshot=" + domainEval.DailySnapshot(c.runtime.ctx),
		"call=" + call.String(),
	}
	if c.account != nil {
		parts = append(parts, fmt.Sprintf("account=%d/%d", c.account.scope.Owner, *c.account.scope.Revision))
	}
	return strings.Join(parts, "|"), true
}

func cacheTime(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.UTC().Format(time.RFC3339Nano)
}
