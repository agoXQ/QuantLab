package evaluator

import (
	"context"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/agoXQ/QuantLab/app/formula/domain/ast"
	domainEval "github.com/agoXQ/QuantLab/app/formula/domain/evaluator"
	domainFunc "github.com/agoXQ/QuantLab/app/formula/domain/function"
	"github.com/agoXQ/QuantLab/app/formula/domain/series"
)

type securityNames struct {
	ctx     context.Context
	port    domainEval.SecurityNamesPort
	asOf    time.Time
	initial []domainEval.SecurityNameKey
	values  map[domainEval.SecurityNameKey]series.StringValue
}

func (n *securityNames) lookup(keys []domainEval.SecurityNameKey) error {
	if n == nil {
		return nil
	}
	keys = append(n.initial, keys...)
	n.initial = nil
	var pending []domainEval.SecurityNameKey
	for _, key := range keys {
		if _, known := n.values[key]; !known && key.Code != "" {
			pending = append(pending, key)
			n.values[key] = series.StringValue{}
		}
	}
	if len(pending) == 0 {
		return nil
	}
	found, err := n.port.LoadSecurityNames(n.ctx, n.asOf, pending)
	if err != nil {
		return fmt.Errorf("读取历史证券名称: %w", err)
	}
	for key, text := range found {
		n.values[key] = series.StringValue{Text: text, Valid: true}
	}
	return nil
}

func collectSecurityCalls(node ast.Node) (calls []*ast.FunctionCall) {
	walkAST(node, func(node ast.Node) {
		if call, ok := node.(*ast.FunctionCall); ok && domainFunc.NeedsSecurityNames(call.Name) {
			calls = append(calls, call)
		}
	})
	return calls
}

func initialSecurityNameKeys(calls []*ast.FunctionCall, req domainEval.Request, bars map[string][]series.Bar) []domainEval.SecurityNameKey {
	// Prefetch the universe once when the first reachable name function runs.
	// Code expressions with runtime arguments collect their own keys on demand.
	var current bool
	lookups := make(map[string]bool)
	for _, call := range calls {
		if call.Name != "GETNAMEOFCODE" {
			current = true
			continue
		}
		if len(call.Args) != 2 {
			continue
		}
		code, ok := call.Args[1].(*ast.StringLiteral)
		if !ok {
			continue
		}
		market, ok := literalMarket(call.Args[0])
		if ok {
			if code := marketCode(market, code.Value); code != "" {
				lookups[code] = true
			}
		}
	}
	keys := make(map[domainEval.SecurityNameKey]bool)
	for _, code := range req.Universe {
		days := securityDays(tailBars(bars[code], req.LookbackBars))
		for _, day := range days {
			if current {
				keys[domainEval.SecurityNameKey{Code: strings.ToUpper(code), Day: day}] = true
			}
			for lookup := range lookups {
				keys[domainEval.SecurityNameKey{Code: lookup, Day: day}] = true
			}
		}
	}
	result := make([]domainEval.SecurityNameKey, 0, len(keys))
	for key := range keys {
		result = append(result, key)
	}
	return result
}

func literalMarket(node ast.Node) (float64, bool) {
	switch n := node.(type) {
	case *ast.NumberLiteral:
		return n.Value, true
	case *ast.UnaryExpression:
		if child, ok := n.Operand.(*ast.NumberLiteral); ok && n.Operator == "-" {
			return -child.Value, true
		}
	}
	return 0, false
}

func securityDays(bars []series.Bar) []time.Time {
	if len(bars) == 0 {
		return []time.Time{{}} // The request as-of day when there is no price axis.
	}
	days := make([]time.Time, len(bars))
	for i, bar := range bars {
		days[i] = bar.Timestamp
	}
	return days
}

func marketCode(market float64, code string) string {
	code = strings.ToUpper(code)
	if code == "" {
		return ""
	}
	var suffix string
	switch market {
	case -1:
		return code
	case 0:
		suffix = ".SZ"
	case 1:
		suffix = ".SH"
	default:
		return ""
	}
	if strings.Contains(code, ".") {
		if !strings.HasSuffix(code, suffix) {
			return ""
		}
		return code
	}
	return code + suffix
}

func (e *evaluator) evalSecurity(c *stockContext, call *ast.FunctionCall) (value, error) {
	code, _, _ := strings.Cut(strings.ToUpper(c.stockCode), ".")
	if call.Name == "CODE" {
		return stringValue(series.StringValue{Text: code, Valid: code != ""}), nil
	}
	args := make([]value, len(call.Args))
	for i, arg := range call.Args {
		out, err := e.evalNode(c, arg)
		if err != nil {
			return value{}, err
		}
		args[i] = out
	}
	if call.Name == "CODELIKE" {
		return makeNumericOutput(args, func(i int) float64 {
			return matchSecurityText(series.StringValue{Text: code, Valid: code != ""}, args[0].stringAt(i), strings.HasPrefix)
		})
	}

	days := securityDays(c.bars)
	keys := make([]domainEval.SecurityNameKey, len(days))
	for i, day := range days {
		lookup := strings.ToUpper(c.stockCode)
		if call.Name == "GETNAMEOFCODE" {
			lookup = ""
			if code := args[1].stringAt(i); code.Valid {
				lookup = marketCode(args[0].numberAt(i), code.Text)
			}
		}
		keys[i] = domainEval.SecurityNameKey{Code: lookup, Day: day}
	}
	if err := c.securityNames.lookup(keys); err != nil {
		return value{}, err
	}
	nameAt := func(i int) series.StringValue {
		if c.securityNames != nil {
			return c.securityNames.values[keys[i]]
		}
		return series.StringValue{}
	}
	last := len(keys) - 1
	if keys[last].Code != "" && !nameAt(last).Valid {
		c.historyWarnings++
	}
	var names value
	if len(c.bars) == 0 {
		names = stringValue(nameAt(0))
	} else {
		samples := make([]series.StringValue, len(keys))
		for i := range samples {
			samples[i] = nameAt(i)
		}
		var err error
		names, err = stringSeriesValue(days, samples)
		if err != nil {
			return value{}, err
		}
	}
	if call.Name == "STKNAME" || call.Name == "GETNAMEOFCODE" {
		return names, nil
	}
	match := strings.HasPrefix
	if call.Name == "NAMEINCLUDE" {
		match = strings.Contains
	}
	return makeNumericOutput([]value{names, args[0]}, func(i int) float64 {
		return matchSecurityText(names.stringAt(i), args[0].stringAt(i), match)
	})
}

func matchSecurityText(text, fragment series.StringValue, match func(string, string) bool) float64 {
	if !text.Valid || !fragment.Valid {
		return math.NaN()
	}
	if match(text.Text, fragment.Text) {
		return 1
	}
	return 0
}

func withSupplementaryBarDates(ctx context.Context, load func(context.Context, domainEval.BarsRequest) (map[string][]series.Bar, error), req domainEval.BarsRequest, bars map[string][]series.Bar) (map[string][]series.Bar, error) {
	var missing []string
	for _, code := range req.StockCodes {
		if len(bars[code]) == 0 {
			missing = append(missing, code)
		}
	}
	if len(missing) == 0 {
		return bars, nil
	}
	req.StockCodes = missing
	dates, err := load(ctx, req)
	if err != nil || len(dates) == 0 {
		return bars, err
	}
	out := make(map[string][]series.Bar, len(bars)+len(dates))
	for code, samples := range bars {
		out[code] = samples
	}
	for code, samples := range dates {
		out[code] = samples
	}
	return out, nil
}
