package function

import "github.com/agoXQ/QuantLab/app/formula/domain/ast"

const (
	IFC      = "IFC"
	TestSkip = "TESTSKIP"
)

func TDXDailyControls() []FunctionDefinition {
	return []FunctionDefinition{
		{
			Name: IFC, Category: CategoryLogical, ReturnType: TypeSeries,
			Description: "按条件的最后一个值只执行一个分支，并返回该分支的值。",
			Args: []ArgDef{
				{Name: "condition", ArgType: "Condition", Required: true},
				{Name: "then", ArgType: TypeAny, Required: true},
				{Name: "else", ArgType: TypeAny, Required: true},
			},
		},
		{
			Name: TestSkip, Category: CategoryLogical, ReturnType: TypeAny,
			Description: "条件最后一个值非零时，跳过本证券当前求值的后续表达式。",
			Args:        []ArgDef{{Name: "condition", ArgType: "Condition", Required: true}},
		},
	}
}

func IsTDXControl(name string) bool { return name == IFC || name == TestSkip }

func ContainsTDXControl(node ast.Node) bool {
	switch n := node.(type) {
	case *ast.FunctionCall:
		if IsTDXControl(n.Name) {
			return true
		}
		for _, arg := range n.Args {
			if ContainsTDXControl(arg) {
				return true
			}
		}
	case *ast.BinaryExpression:
		return ContainsTDXControl(n.Left) || ContainsTDXControl(n.Right)
	case *ast.UnaryExpression:
		return ContainsTDXControl(n.Operand)
	case *ast.Assignment:
		return ContainsTDXControl(n.Value)
	case *ast.Program:
		for _, stmt := range n.Statements {
			if ContainsTDXControl(stmt) {
				return true
			}
		}
	}
	return false
}
