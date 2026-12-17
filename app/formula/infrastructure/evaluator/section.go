package evaluator

import (
	"fmt"
	"math"
	"sort"
	"strings"

	"github.com/agoXQ/QuantLab/app/formula/domain/ast"
	"github.com/agoXQ/QuantLab/app/formula/domain/function"
	"github.com/agoXQ/QuantLab/app/formula/domain/trading"
)

type sectionMember struct {
	code string
	x    float64
}
type sectionResults map[*ast.FunctionCall]map[string]float64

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
	for _, call := range calls {
		name := strings.ToUpper(call.Name)
		groups := map[string][]sectionMember{}
		values := map[string]float64{}
		inactive, missing, invalid, outside := 0, 0, 0, 0
		for _, c := range contexts {
			if err := c.runtime.ctx.Err(); err != nil {
				return nil, err
			}
			values[c.stockCode] = math.NaN()
			view := trading.From(c.runtime.ctx)
			if view != nil && view.Members != nil && !view.Members[c.stockCode] {
				outside++
				continue
			}
			if view != nil && view.Sessions[c.stockCode].Suspended {
				inactive++
				continue
			}
			if len(c.bars) == 0 {
				missing++
				continue
			}
			last := c.bars[len(c.bars)-1]
			if last.Timestamp.Format("2006-01-02") != c.runtime.request.AsOfDate.Format("2006-01-02") {
				missing++
				continue
			}
			if last.Volume <= 0 || last.Close <= 0 {
				inactive++
				continue
			}
			key := ""
			if strings.HasPrefix(name, "INDUSTRY_") {
				key = last.Industry
				if view != nil && view.Members != nil {
					key = view.Industries[c.stockCode]
				}
				if key == "" {
					return nil, fmt.Errorf("CONTEXT_UNVERIFIED: missing historical industry for %s", c.stockCode)
				}
			}
			if view != nil && view.Sessions != nil && (name == "ADVANCE_RATIO" || name == "LIMIT_UP_COUNT") {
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
				invalid++
			}
		}
		var trace trading.SectionTrace
		if len(contexts) > 0 {
			trace = trading.Trace(contexts[0].runtime.ctx)
		}
		label := call.String()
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
		result[call] = values
	}
	return result, nil
}
