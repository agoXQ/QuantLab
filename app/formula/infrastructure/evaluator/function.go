package evaluator

import (
	"fmt"
	"strings"
	"time"

	domainAST "github.com/agoXQ/QuantLab/app/formula/domain/ast"
	domainErrors "github.com/agoXQ/QuantLab/app/formula/domain/errors"
	domainInd "github.com/agoXQ/QuantLab/app/formula/domain/indicators"
	"github.com/agoXQ/QuantLab/app/formula/domain/series"
)

// evalFunctionCall resolves the function in the indicator library, evaluates
// each argument in turn, then dispatches to the indicator implementation.
//
// All built-in indicators in the library accept domainInd.Arg values; this
// function bridges between AST values and indicator args, applying the
// minimal coercion needed (Number stays Number, Bool stays Bool, Series stays
// Series). Indicators broadcast scalars internally where it makes sense.
func (e *evaluator) evalFunctionCall(c *stockContext, call *domainAST.FunctionCall) (value, error) {
	cacheKey := functionCacheKey(c, call)
	if cached, ok := c.fnCache[cacheKey]; ok {
		return cached, nil
	}
	sharedKey, canShare := sharedFunctionCacheKey(c, call)
	if canShare {
		if cached, ok := c.runtime.functionCache.load(sharedKey); ok {
			c.fnCache[cacheKey] = cached
			return cached, nil
		}
	}

	if isTimeframeFunction(call.Name) {
		v, err := e.evalTimeframeCall(c, call)
		if err == nil {
			c.fnCache[cacheKey] = v
			if canShare {
				c.runtime.functionCache.store(sharedKey, v)
			}
		}
		return v, err
	}

	fn, ok := e.indicators.Get(call.Name)
	if !ok {
		return value{}, domainErrors.NewError(domainErrors.ErrUnknownFunction,
			fmt.Sprintf("evaluator: unknown function %s", call.Name))
	}

	args := make([]domainInd.Arg, len(call.Args))
	for i, raw := range call.Args {
		v, err := e.evalNode(c, raw)
		if err != nil {
			return value{}, err
		}
		switch v.kind {
		case valueKindNumber:
			args[i] = domainInd.NumberArg(v.num)
		case valueKindBool:
			// A constant condition still has one observation per loaded bar.
			numeric := 0.0
			if v.bul {
				numeric = 1
			}
			args[i] = domainInd.SeriesArg(series.Repeat(c.timestamps(), numeric))
		case valueKindSeries:
			args[i] = domainInd.SeriesArg(v.ser)
		default:
			return value{}, domainErrors.NewError(domainErrors.ErrTypeError,
				fmt.Sprintf("evaluator: %s arg %d has unknown kind", call.Name, i+1))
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
	v := seriesValue(out)
	c.fnCache[cacheKey] = v
	if canShare {
		c.runtime.functionCache.store(sharedKey, v)
	}
	return v, nil
}

func functionCacheKey(c *stockContext, call *domainAST.FunctionCall) string {
	return fmt.Sprintf("%s|%d|%s", c.cacheScope, c.localsVersion, call.String())
}

func sharedFunctionCacheKey(c *stockContext, call *domainAST.FunctionCall) (string, bool) {
	if c.runtime == nil || c.runtime.functionCache == nil || c.localsVersion != 0 {
		return "", false
	}
	req := c.runtime.request
	parts := []string{
		"fn",
		"stock=" + c.stockCode,
		"scope=" + c.cacheScope,
		"asof=" + cacheTime(req.AsOfDate),
		fmt.Sprintf("lookback=%d", req.LookbackBars),
		"version=" + req.DataVersion,
		"call=" + call.String(),
	}
	return strings.Join(parts, "|"), true
}

func cacheTime(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.UTC().Format(time.RFC3339Nano)
}
