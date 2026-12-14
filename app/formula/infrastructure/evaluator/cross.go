package evaluator

import (
	"context"
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/agoXQ/QuantLab/app/formula/domain/ast"
	"github.com/agoXQ/QuantLab/app/formula/domain/compiler"
	domain "github.com/agoXQ/QuantLab/app/formula/domain/evaluator"
	"github.com/agoXQ/QuantLab/app/formula/domain/function"
	"github.com/agoXQ/QuantLab/app/formula/domain/series"
	v "github.com/agoXQ/QuantLab/app/formula/domain/variable"
)

const (
	maxIndicatorDepth = 16
	maxIndicatorPlans = 64
	maxCrossMembers   = 6000
	maxCrossSamples   = 1_000_000
)

type indicatorOutput struct {
	name string
	line int
}

type indicatorSample struct {
	output indicatorOutput
	code   string
}

type crossContextKey struct{}

type crossEvaluation struct {
	ctx         context.Context
	request     domain.Request
	port        domain.DataPort
	rawPlans    map[string]*compiler.ExecutionPlan
	plans       map[indicatorOutput]*compiler.ExecutionPlan
	descendants map[indicatorOutput]map[string]bool
	depth       map[indicatorOutput]int
	active      map[string]bool
	static      map[string]bool
	labels      map[string]bool

	bars          map[string][]series.Bar
	series        map[indicatorSample]map[string]float64
	memberships   map[boardPoint]boardMembers
	statistics    map[statPoint]statResult
	statSamples   int
	fields        map[domain.CrossFieldPoint]map[string]float64
	wantedFields  map[string]bool
	rootDays      []time.Time
	samples       int
	memberSamples int
}

func crossCalls(node ast.Node) (calls []*ast.FunctionCall) {
	walkAST(node, func(n ast.Node) {
		if call, ok := n.(*ast.FunctionCall); ok {
			if _, cross := function.TDXCross(call.Name); cross {
				calls = append(calls, call)
			}
		}
	})
	return calls
}

func compileCross(ctx context.Context, req domain.Request, port domain.DataPort, calls []*ast.FunctionCall) (*crossEvaluation, error) {
	state := &crossEvaluation{ctx: ctx, request: req, port: port,
		rawPlans: make(map[string]*compiler.ExecutionPlan), plans: make(map[indicatorOutput]*compiler.ExecutionPlan), descendants: make(map[indicatorOutput]map[string]bool), depth: make(map[indicatorOutput]int),
		active: make(map[string]bool), static: make(map[string]bool), labels: make(map[string]bool),
		bars: make(map[string][]series.Bar), series: make(map[indicatorSample]map[string]float64),
		memberships: make(map[boardPoint]boardMembers), statistics: make(map[statPoint]statResult), fields: make(map[domain.CrossFieldPoint]map[string]float64),
		wantedFields: make(map[string]bool)}
	if err := state.resolve(ctx, calls, nil); err != nil {
		return nil, err
	}
	return state, nil
}

func referenceOutput(call *ast.FunctionCall) indicatorOutput {
	name, _ := call.Args[1].(*ast.StringLiteral)
	return indicatorOutput{strings.ToUpper(name.Value), literalNumber(call.Args[2])}
}

func (s *crossEvaluation) resolve(ctx context.Context, calls []*ast.FunctionCall, path []string) error {
	for _, call := range calls {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := function.ValidateTDXCross(call); err != nil {
			return err
		}
		if literal, ok := call.Args[0].(*ast.StringLiteral); ok {
			if call.Name == function.CalcStockIndex {
				s.static[normalizeCrossCode(literal.Value)] = true
			} else {
				s.labels[literal.Value] = true
			}
		}
		if call.Name == function.HorCalc {
			field, weight := crossFields(call)
			for _, name := range []string{field, weight} {
				if name != "" {
					s.wantedFields[name] = true
				}
			}
			continue
		}
		output := referenceOutput(call)
		if s.active[output.name] {
			return fmt.Errorf("循环指标引用 %s", strings.Join(append(path, output.name), " → "))
		}
		if s.plans[output] != nil {
			if len(path)+s.depth[output] > maxIndicatorDepth {
				return errors.New("跨证券指标依赖超过深度上限")
			}
			for _, name := range path {
				if s.descendants[output][name] {
					return fmt.Errorf("循环指标引用 %s → %s → %s", strings.Join(path, " → "), output.name, name)
				}
			}
			continue
		}
		if len(path) >= maxIndicatorDepth || len(s.plans)+len(path) >= maxIndicatorPlans {
			return errors.New("跨证券指标依赖超过深度或数量上限")
		}
		raw := s.rawPlans[output.name]
		if raw == nil {
			var err error
			raw, err = domain.ResolveIndicator(ctx, output.name)
			if err != nil {
				return fmt.Errorf("读取命名指标 %s: %w", output.name, err)
			}
			if raw == nil {
				return fmt.Errorf("命名指标 %s 不存在或不可用", output.name)
			}
			s.rawPlans[output.name] = raw
		}
		node, err := indicatorLine(raw.Root, output.line)
		if err != nil {
			return fmt.Errorf("指标 %s: %w", output.name, err)
		}
		s.active[output.name] = true
		children := crossCalls(node)
		err = s.resolve(ctx, children, append(path, output.name))
		delete(s.active, output.name)
		if err != nil {
			return err
		}
		descendants := make(map[string]bool)
		depth := 1
		for _, call := range children {
			if call.Name != function.HorCalc {
				child := referenceOutput(call)
				depth = max(depth, 1+s.depth[child])
				descendants[child.name] = true
				for path := range s.descendants[child] {
					descendants[path] = true
				}
			}
		}
		s.descendants[output] = descendants
		s.depth[output] = depth
		s.plans[output] = &compiler.ExecutionPlan{Root: node, PlanType: compiler.PlanTypeValue}
	}
	return nil
}

func indicatorLine(root ast.Node, line int) (ast.Node, error) {
	if program, ok := root.(*ast.Program); ok {
		var outputs []int
		for i, stmt := range program.Statements {
			if assignment, ok := stmt.(*ast.Assignment); ok && assignment.Output {
				outputs = append(outputs, i)
			}
		}
		if len(outputs) > 0 {
			if line <= 0 || line > len(outputs) {
				return nil, fmt.Errorf("输出序号 %d 超出 %d 条指标线", line, len(outputs))
			}
			return &ast.Program{Statements: program.Statements[:outputs[line-1]+1]}, nil
		}
	}
	if line != 1 {
		return nil, fmt.Errorf("输出序号 %d 超出单一指标输出", line)
	}
	return root, nil
}

func normalizeCrossCode(input string) string {
	code := strings.ToUpper(strings.TrimSpace(input))
	for _, market := range []string{"SH", "SZ", "BJ"} {
		if strings.HasPrefix(code, market) {
			symbol := strings.TrimPrefix(code[2:], "_")
			if len(symbol) == 6 && strings.Trim(symbol, "0123456789") == "" {
				return symbol + "." + market
			}
		}
	}
	return code
}

var shanghaiTradingZone = time.FixedZone("Asia/Shanghai", 8*3600)

func marketDay(day, asOf time.Time) string {
	if day.IsZero() {
		day = asOf
	}
	return day.In(shanghaiTradingZone).Format(time.DateOnly)
}

func (s *crossEvaluation) loadBars(ctx context.Context, req domain.BarsRequest) (map[string][]series.Bar, error) {
	pending := make(map[string]bool)
	for _, code := range req.StockCodes {
		if _, loaded := s.bars[code]; !loaded {
			pending[code] = true
		}
	}
	for code := range s.static {
		if _, loaded := s.bars[code]; code != "" && !loaded {
			pending[code] = true
		}
	}
	if len(s.bars)+len(pending) > maxCrossMembers {
		return nil, errors.New("跨证券计算的证券范围超过 6000")
	}
	if len(pending) > 0 {
		if (len(s.bars)+len(pending))*(req.LookbackBars+1) > maxCrossSamples {
			return nil, errors.New("跨证券计算的日线样本超过上限")
		}
		batch := req
		batch.StockCodes = sortedSet(pending)
		load := s.port.LoadBars
		if port, ok := s.port.(domain.CrossBarsPort); ok {
			load = port.LoadCrossBars
		}
		loaded, err := load(ctx, batch)
		if err != nil {
			return nil, err
		}
		for _, code := range batch.StockCodes {
			s.bars[code] = tailBars(loaded[code], req.LookbackBars)
		}
	}
	out := make(map[string][]series.Bar, len(req.StockCodes))
	for _, code := range req.StockCodes {
		out[code] = s.bars[code]
	}
	return out, nil
}

func sortedSet(values map[string]bool) []string {
	out := make([]string, 0, len(values))
	for value := range values {
		out = append(out, value)
	}
	sort.Strings(out)
	return out
}

func (e *evaluator) evaluateIndicator(s *crossEvaluation, output indicatorOutput, members []string) error {
	if err := s.ctx.Err(); err != nil {
		return err
	}
	var pending []string
	for _, code := range members {
		if _, found := s.series[indicatorSample{output, code}]; !found {
			pending = append(pending, code)
		}
	}
	if len(pending) == 0 {
		return nil
	}
	if s.samples+len(pending)*(s.request.LookbackBars+1) > maxCrossSamples {
		return errors.New("跨证券指标输出的样本数超过上限")
	}
	s.samples += len(pending) * (s.request.LookbackBars + 1)
	req := s.request
	req.Universe = pending
	_, err := e.evaluate(context.WithValue(s.ctx, crossContextKey{}, s), s.plans[output], req,
		func(code string, bars []series.Bar, result value) error {
			if result.kind == valueKindString {
				return fmt.Errorf("指标 %s 的第 %d 个输出必须是数值", output.name, output.line)
			}
			values := make(map[string]float64, len(bars))
			for i, bar := range bars {
				if i%128 == 0 {
					if err := s.ctx.Err(); err != nil {
						return err
					}
				}
				if number := result.numberAt(i); validCrossValue(number) {
					values[marketDay(bar.Timestamp, req.AsOfDate)] = number
				}
			}
			s.series[indicatorSample{output, code}] = values
			return nil
		})
	return err
}

func validCrossValue(value float64) bool {
	return !math.IsNaN(value) && !math.IsInf(value, 0)
}

func (e *evaluator) evalCross(c *stockContext, call *ast.FunctionCall) (value, error) {
	s := c.cross
	if err := s.ctx.Err(); err != nil {
		return value{}, err
	}
	selector, err := e.evalNode(c, call.Args[0])
	if err != nil {
		return value{}, err
	}
	if !selector.acceptsString() {
		return value{}, fmt.Errorf("%s 的证券或板块参数须为字符串", call.Name)
	}
	var missing bool
	var values []float64
	days := securityDays(c.bars)
	if call.Name == function.CalcStockIndex {
		values, err = e.crossReference(s, call, selector, days)
	} else {
		values, missing, err = e.crossStatistics(s, c.stockCode, call, selector, days)
	}
	if err != nil {
		return value{}, err
	}
	if missing || !validCrossValue(values[len(values)-1]) {
		c.historyWarnings++
	}
	if len(c.bars) == 0 {
		return numberValue(values[0]), nil
	}
	result, err := series.NewSeries(days, values)
	return seriesValue(result), err
}

func (e *evaluator) crossReference(s *crossEvaluation, call *ast.FunctionCall, input value, days []time.Time) ([]float64, error) {
	output := referenceOutput(call)
	set := make(map[string]bool)
	codes := make([]string, len(days))
	for i := range days {
		if sample := input.stringAt(i); sample.Valid {
			if code := normalizeCrossCode(sample.Text); code != "" {
				codes[i], set[code] = code, true
			}
		}
	}
	if err := e.evaluateIndicator(s, output, sortedSet(set)); err != nil {
		return nil, err
	}
	nums := make([]float64, len(days))
	for i, day := range days {
		nums[i] = observedNumber(s.series[indicatorSample{output, codes[i]}], marketDay(day, s.request.AsOfDate))
	}
	return nums, nil
}

func crossFields(call *ast.FunctionCall) (field, weight string) {
	if literalNumber(call.Args[1]) == 105 {
		field = v.DailyPctChange
	}
	if literalNumber(call.Args[2]) == 2 {
		weight = [...]string{v.DailyTotalShares, v.DailyFloatShares, "", v.DailyFloatCap, v.DailyTotalCap}[literalNumber(call.Args[3])]
	}
	return field, weight
}

// ReplayIndicators resolves the same output lines and cycles as execution.
func ReplayIndicators(ctx context.Context, root ast.Node, resolver domain.IndicatorResolver) ([]ast.Node, []string, error) {
	state, err := compileCross(domain.WithIndicatorResolver(ctx, resolver), domain.Request{}, nil, crossCalls(root))
	if err != nil {
		return nil, nil, err
	}
	var nodes []ast.Node
	for _, plan := range state.plans {
		nodes = append(nodes, plan.Root)
	}
	var codes []string
	for code := range state.static {
		codes = append(codes, code)
	}
	return nodes, codes, nil
}
