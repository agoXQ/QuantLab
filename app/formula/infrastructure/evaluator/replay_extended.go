package evaluator

import (
	"context"
	"strings"
	"time"

	"github.com/agoXQ/QuantLab/app/formula/domain/ast"
	domain "github.com/agoXQ/QuantLab/app/formula/domain/evaluator"
	"github.com/agoXQ/QuantLab/app/formula/domain/function"
)

// ReplayCalls uses the evaluator's AST traversal and literal semantics.
func ReplayCalls(root ast.Node) (out []*ast.FunctionCall) {
	walkAST(root, func(n ast.Node) {
		if c, ok := n.(*ast.FunctionCall); ok {
			out = append(out, c)
		}
	})
	return
}
func ReplayName(call *ast.FunctionCall) string {
	if len(call.Args) != 2 {
		return ""
	}
	m, ok := literalMarket(call.Args[0])
	s, literal := call.Args[1].(*ast.StringLiteral)
	if !ok || !literal {
		return ""
	}
	return marketCode(m, s.Value)
}
func ReplayDividend(ctx context.Context, data *domain.CompanyData, code string, end time.Time, c *ast.FunctionCall) (string, bool) {
	d, _, ok := findDividend(ctx, data, code, data.EventStart, end, literalNumber(c.Args[0]), literalNumber(c.Args[1]))
	return d, ok
}
func ReplayBoard(day *domain.BlockDay, label string) ([]string, bool) {
	m := completeMembers(day, label)
	return m.codes, m.known
}
func ReplayBlockReady(day *domain.BlockDay, code string, c *ast.FunctionCall) bool {
	if day == nil {
		return false
	}
	def, ok := function.TDXBlock(c.Name)
	if !ok {
		return false
	}
	var a blockArguments
	if len(c.Args) > 0 {
		if label, ok := c.Args[0].(*ast.StringLiteral); ok {
			a.name = label.Value
		} else {
			a.first = literalNumber(c.Args[0])
		}
	}
	if len(c.Args) > 1 {
		a.second = literalNumber(c.Args[1])
	}
	if c.Name == "HYSJL" || c.Name == "HYSYL" {
		if day.Quotes[code] == nil {
			if _, ok := matchingBlocks(day, day.Aliases[code], "行业板块"); !ok {
				return false
			}
		}
	}
	if (c.Name == "INBLOCK" || c.Name == "BLOCKSETNUM") && strings.TrimSpace(a.name) == "" {
		return false
	}
	text, num := blockSample(day, code, c.Name, a)
	if def.ReturnType == function.TypeStringSeries {
		return text.Valid
	}
	return validCrossValue(num)
}

func ReplayCrossFields(c *ast.FunctionCall) []string {
	f, w := crossFields(c)
	var fields []string
	if f != "" {
		fields = append(fields, f)
	}
	if w != "" {
		fields = append(fields, w)
	}
	return fields
}
