package evaluator

import (
	"context"
	"fmt"
	"math"
	"sort"
	"strings"

	"github.com/agoXQ/QuantLab/app/formula/domain/ast"
	"github.com/agoXQ/QuantLab/app/formula/domain/function"
	"github.com/agoXQ/QuantLab/app/formula/domain/trading"
	"github.com/agoXQ/QuantLab/pkg/replaydata"
)

type sectionMember struct {
	code string
	x    float64
}
type sectionResults map[*ast.FunctionCall]map[string]float64

// SectionBatches is scoped to one rule and one close. The first pass keeps
// only scalar inputs. The second pass reads the same full-universe reduction
// for every batch, even when the compiler creates new AST nodes.
type SectionBatches struct {
	inputs []*sectionInput
	ready  bool
}
type sectionKey struct{}
type sectionInput struct {
	name, label                         string
	groups                              map[string][]sectionMember
	values                              map[string]float64
	inactive, missing, invalid, outside int
}

func (b *SectionBatches) Context(ctx context.Context) context.Context {
	return context.WithValue(ctx, sectionKey{}, b)
}
func (b *SectionBatches) Reduce(ctx context.Context) bool {
	for _, a := range b.inputs {
		a.reduce(trading.Trace(ctx))
		a.groups = nil
	}
	b.ready = true
	return len(b.inputs) > 0
}

// Materialize a scalar for each member before evaluating its outer expression.
// Missing observations do not receive a rank or contribute to the denominator.
func (e *evaluator) sections(root ast.Node, contexts []*stockContext) (sectionResults, error) {
	result := sectionResults{}
	var calls []*ast.FunctionCall
	// Resolve local variables at their declaration point. Never read an
	// assignment appearing after the section expression.
	locals := map[string]ast.Node{}
	tainted := map[string]bool{}
	var forbidden bool
	var expand func(ast.Node) ast.Node
	expand = func(node ast.Node) ast.Node {
		switch n := node.(type) {
		case *ast.Identifier:
			if trading.Reserved(n.Name) {
				forbidden = true
			}
			if a := locals[strings.ToLower(n.Name)]; a != nil {
				if tainted[strings.ToLower(n.Name)] {
					forbidden = true
				}
				return a
			}
		case *ast.BinaryExpression:
			return &ast.BinaryExpression{Left: expand(n.Left), Right: expand(n.Right), Operator: n.Operator}
		case *ast.UnaryExpression:
			return &ast.UnaryExpression{Operator: n.Operator, Operand: expand(n.Operand)}
		case *ast.FunctionCall:
			if function.IsSection(strings.ToUpper(n.Name)) {
				forbidden = true
			}
			call := &ast.FunctionCall{Name: n.Name}
			for _, arg := range n.Args {
				call.Args = append(call.Args, expand(arg))
			}
			return call
		}
		return node
	}
	inputs := map[*ast.FunctionCall]ast.Node{}
	statements := []ast.Node{root}
	if p, ok := root.(*ast.Program); ok {
		statements = p.Statements
	}
	for _, stmt := range statements {
		walkAST(stmt, func(n ast.Node) {
			if call, ok := n.(*ast.FunctionCall); ok && function.IsSection(strings.ToUpper(call.Name)) {
				calls = append(calls, call)
				if len(call.Args) > 0 {
					inputs[call] = expand(call.Args[0])
				}
			}
		})
		if a, ok := stmt.(*ast.Assignment); ok {
			old := forbidden
			expanded := expand(a.Value)
			if forbidden && !old {
				expanded = a.Value
			}
			locals[strings.ToLower(a.Name)] = expanded
			tainted[strings.ToLower(a.Name)] = forbidden
			forbidden = old
		}
	}
	if forbidden {
		return nil, fmt.Errorf("CONTEXT_NOT_ALLOWED: section")
	}
	if len(contexts) == 0 {
		return result, nil
	}
	batch, _ := contexts[0].runtime.ctx.Value(sectionKey{}).(*SectionBatches)
	for i, call := range calls {
		name := strings.ToUpper(call.Name)
		label := call.String()
		var a *sectionInput
		if batch != nil && i < len(batch.inputs) {
			a = batch.inputs[i]
			if a.name != name || a.label != label {
				return nil, fmt.Errorf("section expression changed within a close")
			}
			if batch.ready {
				result[call] = a.values
				continue
			}
		} else {
			a = &sectionInput{name: name, label: label, groups: map[string][]sectionMember{}, values: map[string]float64{}}
			if batch != nil {
				batch.inputs = append(batch.inputs, a)
			}
		}
		groups, values := a.groups, a.values
		for _, c := range contexts {
			if err := c.runtime.ctx.Err(); err != nil {
				return nil, err
			}
			values[c.stockCode] = math.NaN()
			view := trading.From(c.runtime.ctx)
			if view != nil && view.Members != nil && !view.Members[c.stockCode] {
				a.outside++
				continue
			}
			if view != nil && view.Sessions[c.stockCode].Suspended {
				a.inactive++
				continue
			}
			if len(c.bars) == 0 {
				a.missing++
				continue
			}
			last := c.bars[len(c.bars)-1]
			if last.Timestamp.Format("2006-01-02") != c.runtime.request.AsOfDate.Format("2006-01-02") {
				a.missing++
				continue
			}
			if last.Volume <= 0 || last.Close <= 0 {
				a.inactive++
				continue
			}
			var frozen *replaydata.Observation
			if snap := replaydata.Get(c.runtime.ctx); snap != nil {
				frozen = snap.Daily[c.stockCode][last.Timestamp.Format("2006-01-02")]
			}
			key := ""
			if strings.HasPrefix(name, "INDUSTRY_") {
				key = last.Industry
				if view != nil && view.Members != nil {
					key = view.Industries[c.stockCode]
				}
				if frozen != nil {
					key = frozen.Industry
				}
				if key == "" {
					return nil, fmt.Errorf("CONTEXT_UNVERIFIED: missing historical industry for %s", c.stockCode)
				}
			}
			if frozen != nil && (name == "ADVANCE_RATIO" || name == "LIMIT_UP_COUNT") {
				last.Close = frozen.Values["raw_close"]
				last.PreClose = frozen.Values["pre_close"]
				last.UpperLimit, last.LimitKnown = frozen.Values["upper"]
				if last.Close <= 0 {
					return nil, fmt.Errorf("CONTEXT_UNVERIFIED: raw close for %s", c.stockCode)
				}
			} else if view != nil && view.Sessions != nil && (name == "ADVANCE_RATIO" || name == "LIMIT_UP_COUNT") {
				session, ok := view.Sessions[c.stockCode]
				if !ok || !(session.Close > 0) {
					return nil, fmt.Errorf("CONTEXT_UNVERIFIED: session for %s", c.stockCode)
				}
				last.PreClose = session.Reference
				last.UpperLimit = session.Upper
				last.LimitKnown = true
				last.Close = session.Close
			}
			var x float64
			switch name {
			case "ADVANCE_RATIO":
				if last.PreClose <= 0 {
					return nil, fmt.Errorf("CONTEXT_UNVERIFIED: missing reference price for %s", c.stockCode)
				}
				if last.Close > last.PreClose {
					x = 1
				}
			case "LIMIT_UP_COUNT":
				if !last.LimitKnown {
					return nil, fmt.Errorf("CONTEXT_UNVERIFIED: missing upper limit for %s", c.stockCode)
				}
				if last.UpperLimit > 0 && last.Close >= last.UpperLimit {
					x = 1
				}
			default:
				if len(call.Args) != 1 {
					return nil, fmt.Errorf("%s expects one argument", name)
				}
				v, err := e.evalNode(c, inputs[call])
				if err != nil {
					return nil, err
				}
				x = v.asNumber()
			}
			if !math.IsNaN(x) && !math.IsInf(x, 0) {
				groups[key] = append(groups[key], sectionMember{c.stockCode, x})
			} else {
				a.invalid++
			}
		}
		if batch == nil {
			a.reduce(trading.Trace(contexts[0].runtime.ctx))
		}
		result[call] = values
	}
	return result, nil
}
func (a *sectionInput) reduce(trace trading.SectionTrace) {
	groups, values, name, label := a.groups, a.values, a.name, a.label
	inactive, missing, invalid, outside := a.inactive, a.missing, a.invalid, a.outside
	for _, members := range groups {
		sort.Slice(members, func(i, j int) bool {
			if members[i].x == members[j].x {
				return members[i].code < members[j].code
			}
			return members[i].x > members[j].x
		})
		sum := 0.0
		for _, m := range members {
			sum += m.x
		}
		rank := 1
		for i, m := range members {
			if trace != nil {
				if trace[m.code] == nil {
					trace[m.code] = map[string]float64{}
				}
				row := trace[m.code]
				row[label+".sample_size"] = float64(len(members))
				row[label+".outside"] = float64(outside)
				row[label+".inactive"] = float64(inactive)
				row[label+".missing"] = float64(missing)
				row[label+".invalid"] = float64(invalid)
			}
			if i > 0 && m.x != members[i-1].x {
				rank = i + 1
			}
			switch name {
			case "RANK", "INDUSTRY_RANK":
				values[m.code] = float64(rank)
			case "PERCENT_RANK":
				values[m.code] = 1
				if len(members) > 1 {
					values[m.code] -= float64(rank-1) / float64(len(members)-1)
				}
			case "LIMIT_UP_COUNT":
				values[m.code] = sum
			default:
				values[m.code] = sum / float64(len(members))
			}
		}
	}
}
