// Package evaluator implements the AST evaluator for the Formula Engine.
//
// It traverses an ExecutionPlan once per stock in the requested universe,
// resolves identifiers against the per-stock data context, dispatches
// function calls through the indicator library, and produces a typed
// per-stock value. The application layer reduces those values into the
// shape the plan promises (FILTER -> Selection, SORT -> Ranking,
// VALUE -> ValueMap).
package evaluator

import (
	"context"
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	domainAST "github.com/agoXQ/QuantLab/app/formula/domain/ast"
	domainCompiler "github.com/agoXQ/QuantLab/app/formula/domain/compiler"
	domainErrors "github.com/agoXQ/QuantLab/app/formula/domain/errors"
	domainEval "github.com/agoXQ/QuantLab/app/formula/domain/evaluator"
	"github.com/agoXQ/QuantLab/app/formula/domain/function"
	domainInd "github.com/agoXQ/QuantLab/app/formula/domain/indicators"
	"github.com/agoXQ/QuantLab/app/formula/domain/series"
	"github.com/agoXQ/QuantLab/app/formula/domain/trading"
	domainVar "github.com/agoXQ/QuantLab/app/formula/domain/variable"
	"github.com/agoXQ/QuantLab/pkg/formulaprofile"
	"github.com/agoXQ/QuantLab/pkg/replaydata"
	"github.com/agoXQ/QuantLab/pkg/replaymetrics"
)

// evaluator implements the domain Evaluator interface.
type evaluator struct {
	indicators domainInd.Library
	variables  domainVar.Registry
}

// New builds an evaluator wired to the given indicator library and variable
// registry. Both dependencies are immutable lookup tables; the evaluator
// itself holds no per-call state and is therefore safe for concurrent use.
func New(library domainInd.Library, variables domainVar.Registry) domainEval.Evaluator {
	return &evaluator{
		indicators: library,
		variables:  variables,
	}
}

func (e *evaluator) Evaluate(
	ctx context.Context,
	plan *domainCompiler.ExecutionPlan,
	req domainEval.Request,
) (*domainEval.Result, error) {
	result, err := e.evaluate(ctx, plan, req, nil)
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	return result, err
}

type seriesCapture func(code string, bars []series.Bar, value value) error

func (e *evaluator) evaluate(ctx context.Context, plan *domainCompiler.ExecutionPlan, req domainEval.Request, capture seriesCapture) (*domainEval.Result, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if plan == nil || plan.Root == nil {
		return nil, domainErrors.NewError(domainErrors.ErrSyntaxError, "evaluator: empty plan")
	}
	if len(req.Universe) == 0 {
		return emptyResult(plan.PlanType), nil
	}
	if req.LookbackBars <= 0 {
		req.LookbackBars = defaultLookback
	}

	deps, ok := dataPortFromContext(ctx)
	if !ok {
		return nil, fmt.Errorf("evaluator: no DataPort in context (use evaluator.WithDataPort)")
	}

	barRequest := domainEval.BarsRequest{
		StockCodes:   req.Universe,
		AsOfDate:     req.AsOfDate,
		LookbackBars: req.LookbackBars,
		DataVersion:  req.DataVersion,
		Timeframe:    "day",
	}
	dailyFields, needsCanonicalBars := collectDailyFields(plan.Root, e.variables)
	tdx := formulaprofile.FromContext(ctx) == formulaprofile.TDXDailyV1
	var nameCalls []*domainAST.FunctionCall
	var blockQuery domainEval.BlockQuery
	var companyQuery domainEval.CompanyQuery
	var crosses []*domainAST.FunctionCall
	var needsAccount, mayUseAccountBlocks bool
	if tdx {
		nameCalls = collectSecurityCalls(plan.Root)
		blockQuery = planBlockQuery(plan.Root)
		companyQuery = companyDependencies(plan.Root)
		crosses = crossCalls(plan.Root)
		needsAccount = needsAccountData(plan.Root)
		mayUseAccountBlocks = needsAccountBlocks(plan.Root)
		if len(crosses) > 0 {
			needsCanonicalBars = true
		}
	}
	keys, filter, refErr := referenceDependencies(plan.Root, replaydata.Filters(ctx) != nil)
	if refErr != nil {
		return nil, refErr
	}
	loadRefs := tdx && req.Screen && len(keys) > 0 && replaydata.Get(ctx) == nil
	if loadRefs {
		needsCanonicalBars = true
		req.RuntimeCache = nil
	}
	if tdx &&
		(loadRefs || len(dailyFields) > 0 || len(nameCalls) > 0 || len(blockQuery.Datasets) > 0 || len(crosses) > 0 || hasCompanyData(companyQuery)) && domainEval.DailySnapshot(ctx) == "" {
		if source, ok := deps.(domainEval.DailySnapshotSource); ok {
			id, err := source.LatestDailySnapshot(ctx)
			if err != nil {
				return nil, fmt.Errorf("pin daily data: %w", err)
			}
			ctx = domainEval.WithDailySnapshot(ctx, id)
		}
	}
	cross, _ := ctx.Value(crossContextKey{}).(*crossEvaluation)
	if cross == nil && len(crosses) > 0 {
		req.RuntimeCache = nil
		var err error
		cross, err = compileCross(ctx, req, deps, crosses)
		if err != nil {
			return nil, err
		}
		if function.ContainsTDXControl(plan.Root) {
			clear(cross.static)
		}
	}
	metrics := collectFinancialIdentifiers(plan.Root, e.variables)
	hasFlow := formulaprofile.FromContext(ctx) == formulaprofile.TDXDailyV1 && function.ContainsTDXControl(plan.Root)
	deferDaily := hasFlow && len(dailyFields) > 0
	if deferDaily && (hasCompanyData(companyQuery) || needsAccount || mayUseAccountBlocks) {
		needsCanonicalBars = true
	}
	if hasFlow && (deferDaily || len(metrics) > 0) {
		req.RuntimeCache = nil
	}
	loadBars := deps.LoadBars
	if cross != nil {
		loadBars = cross.loadBars
	}
	var dailyPort domainEval.DailyFieldsPort
	if len(dailyFields) > 0 && !deferDaily {
		var ok bool
		dailyPort, ok = deps.(domainEval.DailyFieldsPort)
		if !ok {
			return nil, fmt.Errorf("当前数据源不支持 DaoShare 日线字段")
		}
		if !needsCanonicalBars {
			loadBars = dailyPort.LoadDailyFieldBars
		}
	}
	if port, ok := deps.(domainEval.DailyClosePort); ok {
		if tdx && !req.Screen && capture == nil && cross == nil && dailyPort == nil && len(metrics) == 0 && len(keys) == 0 && !hasFlow {
			if result, err := e.dailyFilter(ctx, plan, port, barRequest); result != nil || err != nil {
				return result, err
			}
		}
		replaymetrics.Add(ctx, "fallback_evals", 1)
	}
	var bars map[string][]series.Bar
	var err error
	if !deferDaily || needsCanonicalBars {
		bars, err = loadBars(ctx, barRequest)
		if err != nil {
			return nil, fmt.Errorf("evaluator: load bars: %w", err)
		}
	}
	if (len(nameCalls) > 0 || len(blockQuery.Datasets) > 0 || hasCompanyData(companyQuery)) && !needsCanonicalBars && len(dailyFields) == 0 && domainEval.DailySnapshot(ctx) != "" {
		var supplementaryDates func(context.Context, domainEval.BarsRequest) (map[string][]series.Bar, error)
		if port, ok := deps.(domainEval.DailyFieldsPort); ok {
			supplementaryDates = port.LoadDailyFieldBars
		}
		if port, ok := deps.(domainEval.BlockBarDatesPort); ok && len(blockQuery.Datasets) > 0 {
			supplementaryDates = port.LoadBlockBarDates
		}
		if supplementaryDates != nil {
			if bars, err = withSupplementaryBarDates(ctx, supplementaryDates, barRequest, bars); err != nil {
				return nil, fmt.Errorf("evaluator: load supplementary trading dates: %w", err)
			}
		}
	}
	if dailyPort != nil {
		// DaoShare observations are refreshed independently of the K-line version.
		req.RuntimeCache = nil
		ownedBars := make(map[string][]series.Bar, len(bars))
		for code, stockBars := range bars {
			ownedBars[code] = append([]series.Bar(nil), tailBars(stockBars, req.LookbackBars)...)
		}
		bars = ownedBars
		if err := dailyPort.LoadDailyFields(ctx, req.AsOfDate, dailyFields, bars); err != nil {
			return nil, err
		}
	}

	var fins map[string]map[string]float64
	if len(metrics) > 0 && !hasFlow {
		fins, err = deps.LoadFinancialsLatest(ctx, domainEval.FinancialsRequest{
			StockCodes:  req.Universe,
			Metrics:     metrics,
			AsOfDate:    req.AsOfDate,
			DataVersion: req.DataVersion,
		})
		if err != nil {
			return nil, fmt.Errorf("evaluator: load financials: %w", err)
		}
	}

	var deferred *controlData
	if hasFlow {
		deferred = &controlData{
			port: deps, request: barRequest, canonical: needsCanonicalBars, bars: bars,
			fields: make(map[string]map[string][]series.Bar), metrics: make(map[string]map[string]map[string]float64),
		}
	}
	var names *securityNames
	if namePort, ok := deps.(domainEval.SecurityNamesPort); tdx && ok && len(nameCalls) > 0 {
		names = &securityNames{ctx: ctx, port: namePort, asOf: req.AsOfDate,
			values: make(map[domainEval.SecurityNameKey]series.StringValue)}
		if !hasFlow {
			names.initial = initialSecurityNameKeys(nameCalls, req, bars)
		}
	}
	var blocks *blockData
	if port, ok := deps.(domainEval.BlockDataPort); ok && len(blockQuery.Datasets) > 0 {
		blocks = newBlockData(ctx, port, req, blockQuery, bars)
	}
	if cross != nil && capture == nil {
		dates := make(map[string]time.Time)
		for _, code := range req.Universe {
			for _, day := range securityDays(bars[code]) {
				dates[marketDay(day, req.AsOfDate)] = day
			}
		}
		for _, day := range dates {
			cross.rootDays = append(cross.rootDays, day)
		}
	}
	var account *accountEvaluation
	if needsAccount || mayUseAccountBlocks {
		account = newAccountEvaluation(ctx, deps, req, bars)
		if hasFlow || mayUseAccountBlocks {
			// Branches retain lazy data access and only reuse per-stock results.
			req.RuntimeCache = nil
		} else if account.fixed == nil {
			if err := account.load(); err != nil {
				return nil, err
			}
		}
	}
	var company *companyEvaluation
	if hasCompanyData(companyQuery) {
		company = newCompanyEvaluation(ctx, deps, req, bars, companyQuery)
	}
	aligned := len(keys) > 0
	if loadRefs {
		ctx, err = withScreenReferences(ctx, deps, keys, bars, req.AsOfDate, req.DataVersion)
		if err != nil {
			return nil, err
		}
	}
	if aligned || filter {
		bars, err = alignReferences(ctx, keys, filter, bars, req.AsOfDate, req.DataVersion)
		if err != nil {
			return nil, err
		}
	}
	var historyInsufficient, stringConversionFailed []string
	stocks := make([]string, 0, len(req.Universe))
	values := make([]value, 0, len(req.Universe))
	hasSections := false
	walkAST(plan.Root, func(n domainAST.Node) {
		if c, ok := n.(*domainAST.FunctionCall); ok && function.IsSection(strings.ToUpper(c.Name)) {
			hasSections = true
		}
	})
	// Runtime inputs are immutable for the walk. Sections need all stocks
	// simultaneously. The sequential walk can reset one scratch context,
	// since result values own their backing series, never the context.
	runtime := newRuntimeContext(ctx, deps, req)
	makeStock := func(code string, ctxStock *stockContext) *stockContext {
		stockBars := tailBars(bars[code], req.LookbackBars)
		// We accept stocks with insufficient history; indicators surface NaN
		// and the reducer drops them. This keeps a single missing security
		// from killing a 5000-stock universe.
		stockFins := fins[code]
		*ctxStock = *newStockContext(code, stockBars, stockFins, runtime)
		ctxStock.controlData = deferred
		ctxStock.securityNames = names
		ctxStock.blocks = blocks
		ctxStock.company = company
		ctxStock.account = account
		ctxStock.cross = cross
		if coverage, ok := deps.(domainEval.HistoryStartPort); ok {
			ctxStock.historyStart = func() bool {
				return len(ctxStock.bars) > 0 && coverage.HasHistoryStart(ctx, barRequest, code, ctxStock.bars[0].Timestamp)
			}
		}
		return ctxStock
	}
	var contexts []*stockContext
	var section sectionResults
	if hasSections {
		for _, code := range req.Universe {
			contexts = append(contexts, makeStock(code, new(stockContext)))
		}
		section, err = e.sections(plan.Root, contexts)
		if err != nil {
			return nil, err
		}
		if b, _ := ctx.Value(sectionKey{}).(*SectionBatches); b != nil && !b.ready {
			return emptyResult(plan.PlanType), nil
		}
	}
	var scratch stockContext
	for i, code := range req.Universe {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if aligned && len(bars[code]) == 0 {
			continue
		}
		var ctxStock *stockContext
		if hasSections {
			ctxStock = contexts[i]
			ctxStock.sections = section
		} else {
			ctxStock = makeStock(code, &scratch)
		}
		stockBars := ctxStock.bars
		v, evalErr := e.evalNode(ctxStock, plan.Root)
		if errors.Is(evalErr, errTestSkip) {
			v = numberValue(math.NaN())
		} else if evalErr != nil {
			return nil, evalErr
		}
		if capture != nil {
			if err := capture(code, stockBars, v); err != nil {
				return nil, err
			}
			continue
		}
		if evalErr == nil && len(crosses) > 0 && v.kind != valueKindString && !validCrossValue(v.asNumber()) {
			ctxStock.historyWarnings++
		}
		if ctxStock.historyWarnings > 0 {
			historyInsufficient = append(historyInsufficient, code)
		}
		if ctxStock.conversionWarnings > 0 {
			stringConversionFailed = append(stringConversionFailed, code)
		}
		stocks = append(stocks, code)
		values = append(values, v)
	}

	if capture != nil {
		return nil, ctx.Err()
	}
	result := reduceResult(plan, stocks, values)
	result.DailySnapshotID = domainEval.DailySnapshot(ctx)
	result.HistoryInsufficient = historyInsufficient
	result.StringConversionFailed = stringConversionFailed
	return result, nil
}

const defaultLookback = 250

// Repository padding must not change recursive seeds relative to replay.
func tailBars(bars []series.Bar, lookback int) []series.Bar {
	if lookback < len(bars)-1 {
		return bars[len(bars)-lookback-1:]
	}
	return bars
}

// evalNode walks the AST rooted at node and returns the typed per-stock value.
func (e *evaluator) evalNode(c *stockContext, node domainAST.Node) (value, error) {
	switch n := node.(type) {
	case *domainAST.Program:
		return e.evalProgram(c, n)
	case *domainAST.Assignment:
		return e.evalAssignment(c, n)
	case *domainAST.BinaryExpression:
		return e.evalBinary(c, n)
	case *domainAST.UnaryExpression:
		return e.evalUnary(c, n)
	case *domainAST.FunctionCall:
		return e.evalFunctionCall(c, n)
	case *domainAST.Identifier:
		return e.evalIdentifier(c, n)
	case *domainAST.NumberLiteral:
		return numberValue(n.Value), nil
	case *domainAST.BoolLiteral:
		return boolValue(n.Value), nil
	case *domainAST.StringLiteral:
		if c.runtime != nil && formulaprofile.FromContext(c.runtime.ctx) == formulaprofile.TDXDailyV1 {
			return stringValue(series.StringValue{Text: n.Value, Valid: true}), nil
		}
		return value{}, domainErrors.NewError(domainErrors.ErrTypeError,
			"evaluator: string literals are not supported in the current DSL")
	default:
		return value{}, domainErrors.NewError(domainErrors.ErrTypeError,
			fmt.Sprintf("evaluator: unsupported AST node %T", node))
	}
}

func (e *evaluator) evalProgram(c *stockContext, p *domainAST.Program) (value, error) {
	if len(p.Statements) == 0 {
		return value{}, domainErrors.NewError(domainErrors.ErrSyntaxError, "evaluator: empty program")
	}
	var last value
	for _, stmt := range p.Statements {
		v, err := e.evalNode(c, stmt)
		if err != nil {
			return value{}, err
		}
		last = v
	}
	return last, nil
}

func (e *evaluator) evalAssignment(c *stockContext, a *domainAST.Assignment) (value, error) {
	v, err := e.evalNode(c, a.Value)
	if err != nil {
		return value{}, err
	}
	if c.locals == nil {
		c.locals = make(map[string]value)
	}
	c.locals[strings.ToLower(a.Name)] = v
	c.localsVersion++
	return v, nil
}

func (e *evaluator) evalIdentifier(c *stockContext, id *domainAST.Identifier) (value, error) {
	upper := strings.ToUpper(id.Name)
	if trading.Reserved(upper) {
		if c.runtime == nil || trading.From(c.runtime.ctx) == nil {
			return value{}, fmt.Errorf("CONTEXT_UNVERIFIED: %s", upper)
		}
		return numberValue(trading.From(c.runtime.ctx).Value(c.stockCode, upper)), nil
	}
	if upper == "TRUE" {
		return boolValue(true), nil
	}
	if upper == "FALSE" {
		return boolValue(false), nil
	}

	if s, ok := c.resolveBuiltinSeries(id.Name); ok {
		return seriesValue(s), nil
	}

	if def, ok := e.variables.GetVariable(id.Name); ok {
		if domainVar.IsDailyField(def.Name) {
			var out series.Series
			if c.controlData != nil {
				var err error
				out, err = c.controlData.daily(c.runtime.ctx, def.Name, c)
				if err != nil {
					return value{}, err
				}
			} else {
				out = c.resolveDailyField(def.Name)
			}
			if last := out.Last(); math.IsNaN(last) || math.IsInf(last, 0) {
				c.historyWarnings++
			}
			return seriesValue(out), nil
		}
		switch def.VarType {
		case domainVar.TypeNumber:
			if c.controlData != nil {
				v, found, err := c.controlData.financial(c.runtime.ctx, def.Name, c.stockCode)
				if err != nil {
					return value{}, err
				}
				if !found {
					v = math.NaN()
				}
				return numberValue(v), nil
			}
			if v, ok := c.resolveFinancial(def.Name); ok {
				return numberValue(v), nil
			}
			return numberValue(math.NaN()), nil
		case domainVar.TypeSeries:
			// Already handled by resolveBuiltinSeries; reaching here means
			// the registry advertises a series identifier that is not yet
			// surfaced by the data context. Surface NaN rather than failing.
			return seriesValue(series.Repeat(c.timestamps(), math.NaN())), nil
		}
	}

	if v, ok := c.locals[strings.ToLower(id.Name)]; ok {
		return v, nil
	}

	return value{}, domainErrors.NewError(domainErrors.ErrUnknownVariable,
		fmt.Sprintf("evaluator: unknown identifier %s", id.Name))
}

// emptyResult returns a zero-valued Result for a plan with no universe.
func emptyResult(planType domainCompiler.PlanType) *domainEval.Result {
	switch planType {
	case domainCompiler.PlanTypeFilter, domainCompiler.PlanTypeSignal:
		return &domainEval.Result{PlanType: planType, Selection: &domainEval.Selection{}}
	case domainCompiler.PlanTypeSort:
		return &domainEval.Result{PlanType: planType, Ranking: &domainEval.Ranking{}}
	default:
		return &domainEval.Result{PlanType: planType, Values: &domainEval.ValueMap{}}
	}
}

// reduceResult turns the per-stock values produced by the evaluator into the
// shape required by the plan type.
func reduceResult(plan *domainCompiler.ExecutionPlan, stocks []string, values []value) *domainEval.Result {
	switch plan.PlanType {
	case domainCompiler.PlanTypeFilter, domainCompiler.PlanTypeSignal:
		out := make([]string, 0, len(stocks))
		for i, v := range values {
			if v.asBool() {
				out = append(out, stocks[i])
			}
		}
		return &domainEval.Result{
			PlanType:  plan.PlanType,
			Selection: &domainEval.Selection{StockCodes: out},
		}
	case domainCompiler.PlanTypeSort:
		return reduceRanking(plan.PlanType, stocks, values)
	default:
		numeric := &domainEval.ValueMap{
			StockCodes: make([]string, 0, len(stocks)),
			Values:     make([]float64, 0, len(stocks)),
		}
		text := &domainEval.StringValueMap{}
		for i, v := range values {
			if v.kind == valueKindString {
				text.StockCodes = append(text.StockCodes, stocks[i])
				text.Values = append(text.Values, v.stringAt(-1))
			} else {
				numeric.StockCodes = append(numeric.StockCodes, stocks[i])
				numeric.Values = append(numeric.Values, v.asNumber())
			}
		}
		result := &domainEval.Result{PlanType: plan.PlanType, Values: numeric}
		if len(text.StockCodes) > 0 {
			result.StringValues = text
		}
		return result
	}
}

func reduceRanking(planType domainCompiler.PlanType, stocks []string, values []value) *domainEval.Result {
	type pair struct {
		code  string
		score float64
	}
	pairs := make([]pair, 0, len(stocks))
	for i, v := range values {
		s := v.asNumber()
		if math.IsNaN(s) {
			continue
		}
		pairs = append(pairs, pair{code: stocks[i], score: s})
	}
	sort.SliceStable(pairs, func(i, j int) bool {
		return pairs[i].score > pairs[j].score
	})
	codes := make([]string, len(pairs))
	scores := make([]float64, len(pairs))
	for i, p := range pairs {
		codes[i] = p.code
		scores[i] = p.score
	}
	return &domainEval.Result{
		PlanType: planType,
		Ranking:  &domainEval.Ranking{StockCodes: codes, Scores: scores},
	}
}
