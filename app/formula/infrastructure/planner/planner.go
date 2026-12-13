package planner

import (
	"context"
	"strings"

	"github.com/agoXQ/QuantLab/app/formula/domain/function"

	domainAST "github.com/agoXQ/QuantLab/app/formula/domain/ast"
	domainCompiler "github.com/agoXQ/QuantLab/app/formula/domain/compiler"
)

type planner struct{}

// NewPlanner creates a new execution plan generator.
func NewPlanner() domainCompiler.Planner {
	return &planner{}
}

func (p *planner) Plan(_ context.Context, node domainAST.Node) (*domainCompiler.ExecutionPlan, error) {
	planType := p.inferPlanType(node)
	return &domainCompiler.ExecutionPlan{
		PlanType:  planType,
		Root:      node,
		Optimized: false,
	}, nil
}

func (p *planner) inferPlanType(node domainAST.Node) domainCompiler.PlanType {
	switch n := node.(type) {
	case *domainAST.UnaryExpression:
		if strings.EqualFold(n.Operator, "NOT") {
			return domainCompiler.PlanTypeFilter
		}
		return domainCompiler.PlanTypeValue
	case *domainAST.BinaryExpression:
		op := strings.ToUpper(n.Operator)
		switch op {
		case "AND", "OR":
			if p.isSignalExpression(n) {
				return domainCompiler.PlanTypeSignal
			}
			return domainCompiler.PlanTypeFilter
		case ">", "<", ">=", "<=", "=", "==", "!=":
			return domainCompiler.PlanTypeFilter
		default:
			return domainCompiler.PlanTypeSort
		}
	case *domainAST.FunctionCall:
		upper := strings.ToUpper(n.Name)
		if upper == function.IFC && len(n.Args) == 3 {
			return p.inferConditionalPlanType(n, nil)
		}
		if upper == "CROSS" || upper == "CROSSDOWN" || upper == "LONGCROSS" || upper == "FILTER" || upper == "EVERY" || upper == "EXIST" {
			return domainCompiler.PlanTypeSignal
		}
		if (upper == "TF" || upper == "LAST_TF") && len(n.Args) == 2 {
			if p.isSignalExpression(n.Args[1]) {
				return domainCompiler.PlanTypeSignal
			}
			if typ, ok := p.inferReturnType(n.Args[1]); ok && typ == "Boolean" {
				return domainCompiler.PlanTypeFilter
			}
			return domainCompiler.PlanTypeValue
		}
		if upper == "ANY_TF" || upper == "EVERY_TF" {
			return domainCompiler.PlanTypeFilter
		}
		if def, ok := p.getReturnType(n); ok && def == "Boolean" {
			return domainCompiler.PlanTypeFilter
		}
		return domainCompiler.PlanTypeValue
	case *domainAST.Identifier:
		return domainCompiler.PlanTypeValue
	case *domainAST.NumberLiteral:
		return domainCompiler.PlanTypeValue
	case *domainAST.BoolLiteral:
		return domainCompiler.PlanTypeFilter
	case *domainAST.Assignment:
		return p.inferPlanType(n.Value)
	case *domainAST.Program:
		return p.inferProgramPlanType(n)
	default:
		return domainCompiler.PlanTypeValue
	}
}

func (p *planner) inferConditionalPlanType(call *domainAST.FunctionCall, locals map[string]domainCompiler.PlanType) domainCompiler.PlanType {
	for _, branch := range call.Args[1:] {
		if control, ok := branch.(*domainAST.FunctionCall); ok && control.Name == function.TestSkip {
			continue
		}
		plan := p.inferPlanTypeWithLocals(branch, locals)
		if plan != domainCompiler.PlanTypeFilter && plan != domainCompiler.PlanTypeSignal {
			return domainCompiler.PlanTypeValue
		}
	}
	return domainCompiler.PlanTypeFilter
}

func (p *planner) inferProgramPlanType(program *domainAST.Program) domainCompiler.PlanType {
	locals := make(map[string]domainCompiler.PlanType)
	last := domainCompiler.PlanTypeValue
	for _, stmt := range program.Statements {
		if assignment, ok := stmt.(*domainAST.Assignment); ok {
			last = p.inferPlanTypeWithLocals(assignment.Value, locals)
			locals[strings.ToLower(assignment.Name)] = last
			continue
		}
		last = p.inferPlanTypeWithLocals(stmt, locals)
	}
	return last
}

func (p *planner) inferPlanTypeWithLocals(node domainAST.Node, locals map[string]domainCompiler.PlanType) domainCompiler.PlanType {
	switch n := node.(type) {
	case *domainAST.FunctionCall:
		if n.Name == function.IFC && len(n.Args) == 3 {
			return p.inferConditionalPlanType(n, locals)
		}
	case *domainAST.Identifier:
		if planType, ok := locals[strings.ToLower(n.Name)]; ok {
			return planType
		}
	case *domainAST.Assignment:
		return p.inferPlanTypeWithLocals(n.Value, locals)
	case *domainAST.BinaryExpression:
		op := strings.ToUpper(n.Operator)
		if op == "AND" || op == "OR" {
			if p.inferPlanTypeWithLocals(n.Left, locals) == domainCompiler.PlanTypeSignal ||
				p.inferPlanTypeWithLocals(n.Right, locals) == domainCompiler.PlanTypeSignal {
				return domainCompiler.PlanTypeSignal
			}
			return domainCompiler.PlanTypeFilter
		}
		if op == ">" || op == "<" || op == ">=" || op == "<=" || op == "=" || op == "==" || op == "!=" {
			return domainCompiler.PlanTypeFilter
		}
		return domainCompiler.PlanTypeSort
	case *domainAST.Program:
		return p.inferProgramPlanType(n)
	}
	return p.inferPlanType(node)
}

func (p *planner) isSignalExpression(node domainAST.Node) bool {
	switch n := node.(type) {
	case *domainAST.FunctionCall:
		upper := strings.ToUpper(n.Name)
		if (upper == "TF" || upper == "LAST_TF") && len(n.Args) == 2 {
			return p.isSignalExpression(n.Args[1])
		}
		return upper == "CROSS" || upper == "CROSSDOWN" || upper == "LONGCROSS" || upper == "FILTER" || upper == "EVERY" || upper == "EXIST"
	case *domainAST.BinaryExpression:
		return p.isSignalExpression(n.Left) || p.isSignalExpression(n.Right)
	case *domainAST.Assignment:
		return p.isSignalExpression(n.Value)
	case *domainAST.Program:
		if len(n.Statements) > 0 {
			return p.isSignalExpression(n.Statements[len(n.Statements)-1])
		}
		return false
	default:
		return false
	}
}

func (p *planner) getReturnType(call *domainAST.FunctionCall) (string, bool) {
	if def, ok := function.TDXBlock(call.Name); ok {
		return def.ReturnType, true
	}
	switch strings.ToUpper(call.Name) {
	case "STRCMP", "FINDSTR", "CODELIKE", "NAMELIKE", "NAMEINCLUDE":
		return "Boolean", true
	case "CROSS", "CROSSDOWN", "LONGCROSS", "FILTER", "EVERY", "EXIST":
		return "Signal", true
	case "MA", "EMA", "SMA", "WMA", "STD", "MACD", "RSI", "KDJ", "BOLL", "ATR", "ROC", "CCI", "WR", "OBV":
		return "Series", true
	case "SUM", "AVG", "ABS", "MAX", "MIN":
		return "Series", true
	case "COUNT", "BARSLAST", "HHVBARS", "LLVBARS":
		return "Number", true
	case "REF", "HHV", "LLV":
		return "Series", true
	case "ANY_TF", "EVERY_TF":
		return "Boolean", true
	default:
		return function.TDXDailyStateType(strings.ToUpper(call.Name))
	}
}

func (p *planner) inferReturnType(node domainAST.Node) (string, bool) {
	switch n := node.(type) {
	case *domainAST.FunctionCall:
		upper := strings.ToUpper(n.Name)
		if (upper == "TF" || upper == "LAST_TF") && len(n.Args) == 2 {
			if inner, ok := p.inferReturnType(n.Args[1]); ok {
				if inner == "Boolean" || inner == "Signal" {
					return "Boolean", true
				}
				if inner == "Series" || inner == "Number" {
					return "Number", true
				}
			}
			return "", false
		}
		if upper == "ANY_TF" || upper == "EVERY_TF" {
			return "Boolean", true
		}
		return p.getReturnType(n)
	case *domainAST.BinaryExpression:
		op := strings.ToUpper(n.Operator)
		if op == "AND" || op == "OR" || op == ">" || op == "<" || op == ">=" || op == "<=" || op == "=" || op == "==" || op == "!=" {
			return "Boolean", true
		}
		left, _ := p.inferReturnType(n.Left)
		right, _ := p.inferReturnType(n.Right)
		if left == "Series" || right == "Series" {
			return "Series", true
		}
		return "Number", true
	case *domainAST.BoolLiteral:
		return "Boolean", true
	case *domainAST.NumberLiteral:
		return "Number", true
	case *domainAST.Identifier:
		return "Series", true
	case *domainAST.Assignment:
		return p.inferReturnType(n.Value)
	case *domainAST.Program:
		if len(n.Statements) == 0 {
			return "", false
		}
		return p.inferReturnType(n.Statements[len(n.Statements)-1])
	default:
		return "", false
	}
}
