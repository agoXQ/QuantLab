package evaluator

import (
	"fmt"
	"math"
	"strings"
	"time"

	domainAST "github.com/agoXQ/QuantLab/app/formula/domain/ast"
	domainErrors "github.com/agoXQ/QuantLab/app/formula/domain/errors"
	domainEval "github.com/agoXQ/QuantLab/app/formula/domain/evaluator"
)

func (e *evaluator) evalTimeframeCall(c *stockContext, call *domainAST.FunctionCall) (value, error) {
	name := strings.ToUpper(call.Name)
	if len(call.Args) != 2 {
		return value{}, domainErrors.NewError(domainErrors.ErrInvalidArgCount,
			fmt.Sprintf("evaluator: %s expects 2 arguments, got %d", name, len(call.Args)))
	}
	if c.runtime == nil || c.runtime.dataPort == nil {
		return value{}, domainErrors.NewError(domainErrors.ErrTypeError,
			fmt.Sprintf("evaluator: %s requires runtime DataPort", name))
	}

	lit, ok := call.Args[0].(*domainAST.StringLiteral)
	if !ok {
		return value{}, domainErrors.NewError(domainErrors.ErrTypeError,
			fmt.Sprintf("evaluator: %s first argument must be a string timeframe", name))
	}
	timeframe := normalizeTimeframe(lit.Value)
	if timeframe == "" {
		return value{}, domainErrors.NewError(domainErrors.ErrTypeError,
			fmt.Sprintf("evaluator: %s timeframe cannot be empty", name))
	}

	req := c.runtime.request
	bars, err := c.runtime.dataPort.LoadBars(c.runtime.ctx, domainEval.BarsRequest{
		StockCodes:   []string{c.stockCode},
		AsOfDate:     timeframeAsOf(req.AsOfDate, timeframe),
		LookbackBars: req.LookbackBars,
		DataVersion:  req.DataVersion,
		Timeframe:    timeframe,
	})
	if err != nil {
		return value{}, fmt.Errorf("evaluator: %s load %s bars: %w", name, timeframe, err)
	}

	subBars := bars[c.stockCode]
	sub := newStockContext(c.stockCode, subBars, c.financials, c.runtime)
	for k, v := range c.locals {
		sub.locals[k] = v
	}
	sub.localsVersion = c.localsVersion
	sub.cacheScope = fmt.Sprintf("tf:%s:%s", timeframe, cacheTime(timeframeAsOf(req.AsOfDate, timeframe)))
	v, err := e.evalNode(sub, call.Args[1])
	if err != nil {
		return value{}, err
	}
	switch name {
	case "ANY_TF":
		return boolValue(anyTimeframeValue(v, req.AsOfDate, timeframe)), nil
	case "EVERY_TF":
		return boolValue(everyTimeframeValue(v, req.AsOfDate, timeframe)), nil
	default:
		return projectTimeframeValue(v), nil
	}
}

func isTimeframeFunction(name string) bool {
	switch strings.ToUpper(name) {
	case "TF", "LAST_TF", "ANY_TF", "EVERY_TF":
		return true
	default:
		return false
	}
}

func projectTimeframeValue(v value) value {
	switch v.kind {
	case valueKindSeries:
		return numberValue(v.ser.Last())
	case valueKindBool:
		return v
	case valueKindNumber:
		return v
	default:
		return numberValue(math.NaN())
	}
}

func anyTimeframeValue(v value, asOf time.Time, timeframe string) bool {
	switch v.kind {
	case valueKindSeries:
		for i := 0; i < v.ser.Len(); i++ {
			if !belongsToTimeframeWindow(v.ser.TimeAt(i), asOf, timeframe) {
				continue
			}
			x := v.ser.At(i)
			if !math.IsNaN(x) && x != 0 {
				return true
			}
		}
		return false
	default:
		return v.asBool()
	}
}

func everyTimeframeValue(v value, asOf time.Time, timeframe string) bool {
	switch v.kind {
	case valueKindSeries:
		seen := false
		for i := 0; i < v.ser.Len(); i++ {
			if !belongsToTimeframeWindow(v.ser.TimeAt(i), asOf, timeframe) {
				continue
			}
			seen = true
			x := v.ser.At(i)
			if math.IsNaN(x) || x == 0 {
				return false
			}
		}
		return seen
	default:
		return v.asBool()
	}
}

func normalizeTimeframe(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "":
		return ""
	case "d", "day", "daily":
		return "day"
	case "w", "week", "weekly":
		return "week"
	case "mon", "month", "monthly":
		return "month"
	case "m", "min", "mins", "minute", "minutes", "1min", "1m":
		return "1m"
	default:
		return strings.ToLower(strings.TrimSpace(raw))
	}
}

func timeframeAsOf(asOf time.Time, timeframe string) time.Time {
	if asOf.IsZero() || timeframe == "day" || timeframe == "week" || timeframe == "month" {
		return asOf
	}
	if asOf.Hour() == 0 && asOf.Minute() == 0 && asOf.Second() == 0 && asOf.Nanosecond() == 0 {
		return asOf.Add(24*time.Hour - time.Nanosecond)
	}
	return asOf
}

func belongsToTimeframeWindow(ts, asOf time.Time, timeframe string) bool {
	if asOf.IsZero() || timeframe == "day" || timeframe == "week" || timeframe == "month" {
		return true
	}
	asOfLocal := asOf.In(ts.Location())
	return ts.Year() == asOfLocal.Year() && ts.YearDay() == asOfLocal.YearDay() && !ts.After(timeframeAsOf(asOfLocal, timeframe))
}
