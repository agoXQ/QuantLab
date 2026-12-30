package evaluator

import (
	"context"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/agoXQ/QuantLab/app/formula/domain/ast"
	domain "github.com/agoXQ/QuantLab/app/formula/domain/evaluator"
	"github.com/agoXQ/QuantLab/app/formula/domain/function"
	"github.com/agoXQ/QuantLab/app/formula/domain/series"
)

type companyEvaluation struct {
	ctx   context.Context
	port  domain.CompanyDataPort
	asOf  time.Time
	mode  string
	query domain.CompanyQuery
	data  *domain.CompanyData
}

func companyDependencies(root ast.Node) (q domain.CompanyQuery) {
	walkAST(root, func(node ast.Node) {
		call, ok := node.(*ast.FunctionCall)
		if !ok {
			return
		}
		switch call.Name {
		case "MAINBUSINESS":
			q.Reports = true
		case "SPLIT":
			q.Events, q.IncludeEarlierEvents = true, true
		case "SPLITBARS":
			q.Events = true
		case "DIVFACTOR":
			q.Factors = true
		}
	})
	return q
}

func hasCompanyData(q domain.CompanyQuery) bool { return q.Reports || q.Events || q.Factors }

func newCompanyEvaluation(ctx context.Context, deps domain.DataPort, req domain.Request, bars map[string][]series.Bar, q domain.CompanyQuery) *companyEvaluation {
	port, _ := deps.(domain.CompanyDataPort)
	mode := "none"
	if p, ok := deps.(domain.AdjustmentModePort); ok {
		mode = p.PriceAdjustmentMode()
	}
	for _, code := range req.Universe {
		for _, day := range securityDays(tailBars(bars[code], req.LookbackBars)) {
			q.Points = append(q.Points, domain.CompanyPoint{Code: code, Day: day})
		}
	}
	return &companyEvaluation{ctx: ctx, port: port, asOf: req.AsOfDate, mode: mode, query: q}
}

func (d *companyEvaluation) load() error {
	if d == nil || d.port == nil {
		return nil
	}
	data, err := d.port.LoadCompanyData(d.ctx, d.asOf, d.query)
	if err != nil {
		return err
	}
	d.data, d.port = data, nil
	return nil
}

func (e *evaluator) evalCompany(c *stockContext, call *ast.FunctionCall, def function.FunctionDefinition) (value, error) {
	state := c.company
	days := securityDays(c.bars)
	last := len(days) - 1
	mode := 0
	if call.Name == "DIVFACTOR" {
		mode = literalNumber(call.Args[0])
		if mode == 0 && state != nil {
			switch state.mode {
			case "pre":
				mode = 1
			case "post":
				mode = 2
			}
		}
		if mode == 0 {
			if len(c.bars) == 0 {
				c.historyWarnings++
				return numberValue(math.NaN()), nil
			}
			return seriesValue(series.Repeat(days, 1)), nil
		}
	}
	if err := state.load(); err != nil {
		return value{}, fmt.Errorf("读取主营与权息数据: %w", err)
	}
	var data *domain.CompanyData
	if state != nil {
		data = state.data
	}
	if def.ReturnType == function.TypeStringSeries {
		values := make([]series.StringValue, len(days))
		if data != nil {
			for i, date := range days {
				name, ok := data.Reports[domain.CompanyPoint{Code: c.stockCode, Day: date}]
				values[i] = series.StringValue{Text: name, Valid: ok}
			}
		}
		if !values[last].Valid {
			c.historyWarnings++
		}
		if len(c.bars) == 0 {
			return stringValue(values[last]), nil
		}
		return stringSeriesValue(days, values)
	}
	values := make([]float64, len(days))
	for i := range days {
		values[i] = math.NaN()
		if data == nil || len(c.bars) == 0 {
			continue
		}
		if err := state.ctx.Err(); err != nil {
			return value{}, err
		}
		switch call.Name {
		case "DIVFACTOR":
			num := data.Factors[domain.CompanyPoint{Code: c.stockCode, Day: days[i]}]
			divisor := 1.0
			if mode == 1 {
				divisor = data.Factors[domain.CompanyPoint{Code: c.stockCode, Day: days[last]}]
			}
			if num > 0 && divisor > 0 && validCrossValue(num/divisor) {
				values[i] = num / divisor
			}
		default:
			offset, kind := literalNumber(call.Args[0]), literalNumber(call.Args[1])
			start := marketDay(days[0], state.asOf)
			if call.Name == "SPLIT" && data.EventStart != "" {
				start = min(data.EventStart, start)
			}
			eventDate, event, ok := findDividend(state.ctx, data, c.stockCode, start, days[i], offset, kind)
			if err := state.ctx.Err(); err != nil {
				return value{}, err
			}
			if !ok {
				continue
			}
			if call.Name == "SPLITBARS" {
				effective := sort.Search(i+1, func(j int) bool { return marketDay(days[j], state.asOf) >= eventDate })
				values[i] = float64(i - effective)
			} else if kind == 0 {
				values[i] = event.Stock / (1 + event.Stock)
			} else {
				values[i] = event.Cash
			}
		}
	}
	if math.IsNaN(values[last]) {
		c.historyWarnings++
	}
	if len(c.bars) == 0 {
		return numberValue(values[last]), nil
	}
	out, err := series.NewSeries(days, values)
	return seriesValue(out), err
}

func findDividend(ctx context.Context, data *domain.CompanyData, code string, firstDate string, end time.Time, offset, kind int) (string, domain.Dividend, bool) {
	code = strings.ToUpper(code)
	if alias := data.Aliases[code]; alias != "" {
		code = alias
	}
	if !strings.Contains(code, ".") {
		return "", domain.Dividend{}, false
	}
	local := end.In(shanghaiTradingZone)
	y, m, d := local.Date()
	day := time.Date(y, m, d, 0, 0, 0, 0, shanghaiTradingZone)
	cutoff := day.AddDate(0, 0, 1).Add(-time.Microsecond)
	if data.AnchorCutoff.Before(cutoff) {
		cutoff = data.AnchorCutoff
	}
	for ; day.Format(time.DateOnly) >= firstDate; day = day.AddDate(0, 0, -1) {
		if ctx.Err() != nil {
			break
		}
		date := day.Format(time.DateOnly)
		sessions := data.Calendar[date]
		session := sort.Search(len(sessions), func(i int) bool { return sessions[i].VisibleAt.After(cutoff) }) - 1
		if session < 0 || sessions[session].Withdrawn {
			break
		}
		if !sessions[session].Open {
			continue
		}
		revisions := data.Events[date]
		pos := sort.Search(len(revisions), func(i int) bool { return revisions[i].VisibleAt.After(cutoff) }) - 1
		if pos < 0 || revisions[pos].Withdrawn {
			break
		}
		event := revisions[pos].Entitlements[code]
		if event.Unresolved {
			break
		}
		if kind != 1 && event.Stock > 0 || kind != 0 && event.Cash > 0 {
			if offset == 0 {
				return date, event, true
			}
			offset--
		}
	}
	return "", domain.Dividend{}, false
}
