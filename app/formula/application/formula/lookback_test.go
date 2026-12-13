package formula

import (
	"context"
	"testing"

	domainAST "github.com/agoXQ/QuantLab/app/formula/domain/ast"
	domainCompiler "github.com/agoXQ/QuantLab/app/formula/domain/compiler"
	domainEval "github.com/agoXQ/QuantLab/app/formula/domain/evaluator"
	domainFunc "github.com/agoXQ/QuantLab/app/formula/domain/function"
	"github.com/agoXQ/QuantLab/app/formula/domain/series"
	domainValidator "github.com/agoXQ/QuantLab/app/formula/domain/validator"
)

func TestInferLookbackBars_RollingAndCross(t *testing.T) {
	node := &domainAST.FunctionCall{
		Name: "CROSS",
		Args: []domainAST.Node{
			&domainAST.FunctionCall{
				Name: "MA",
				Args: []domainAST.Node{&domainAST.Identifier{Name: "CLOSE"}, &domainAST.NumberLiteral{Value: 5}},
			},
			&domainAST.FunctionCall{
				Name: "MA",
				Args: []domainAST.Node{&domainAST.Identifier{Name: "CLOSE"}, &domainAST.NumberLiteral{Value: 20}},
			},
		},
	}

	got, ok := inferLookbackBars(node, false)
	if !ok {
		t.Fatal("expected known lookback")
	}
	if got != 21 {
		t.Fatalf("expected lookback 21, got %d", got)
	}
}

func TestInferLookbackBars_NestedRollingAddsWindows(t *testing.T) {
	node := &domainAST.FunctionCall{
		Name: "MA",
		Args: []domainAST.Node{
			&domainAST.FunctionCall{
				Name: "MA",
				Args: []domainAST.Node{&domainAST.Identifier{Name: "CLOSE"}, &domainAST.NumberLiteral{Value: 20}},
			},
			&domainAST.NumberLiteral{Value: 5},
		},
	}

	got, ok := inferLookbackBars(node, false)
	if !ok {
		t.Fatal("expected known lookback")
	}
	if got != 24 {
		t.Fatalf("expected lookback 24, got %d", got)
	}
}

func TestInferLookbackBars_DynamicPeriodKeepsCallerWindow(t *testing.T) {
	node := &domainAST.FunctionCall{
		Name: "MA",
		Args: []domainAST.Node{&domainAST.Identifier{Name: "CLOSE"}, &domainAST.Identifier{Name: "N"}},
	}
	if _, ok := inferLookbackBars(node, false); ok {
		t.Fatal("expected dynamic period to be unknown")
	}
}

func TestInferLookbackBars_BollUsesPeriodNotWidth(t *testing.T) {
	node := &domainAST.FunctionCall{
		Name: "BOLL",
		Args: []domainAST.Node{
			&domainAST.Identifier{Name: "CLOSE"},
			&domainAST.NumberLiteral{Value: 20},
			&domainAST.NumberLiteral{Value: 2},
		},
	}

	got, ok := inferLookbackBars(node, false)
	if !ok {
		t.Fatal("expected known lookback")
	}
	if got != 20 {
		t.Fatalf("expected BOLL lookback 20, got %d", got)
	}
}

func TestEvaluatorService_ReducesLookbackWhenFormulaWindowIsKnown(t *testing.T) {
	root := &domainAST.BinaryExpression{
		Left: &domainAST.FunctionCall{
			Name: "MA",
			Args: []domainAST.Node{&domainAST.Identifier{Name: "CLOSE"}, &domainAST.NumberLiteral{Value: 20}},
		},
		Operator: ">",
		Right:    &domainAST.NumberLiteral{Value: 0},
	}
	capture := &capturingEvaluator{}
	svc := NewEvaluatorService(stubCompileService{root: root}, capture)

	_, err := svc.Evaluate(context.Background(), EvaluateRequest{
		Formula:      "MA(CLOSE,20)>0",
		Universe:     []string{"000001"},
		LookbackBars: 60,
		DataPort:     stubDataPort{},
	})
	if err != nil {
		t.Fatalf("Evaluate failed: %v", err)
	}
	if capture.lookback != 20 {
		t.Fatalf("expected lookback to be reduced to 20, got %d", capture.lookback)
	}
}

type stubCompileService struct {
	root domainAST.Node
}

func (s stubCompileService) Validate(context.Context, string) (*domainValidator.ValidationResult, error) {
	return &domainValidator.ValidationResult{Valid: true}, nil
}

func (s stubCompileService) Compile(context.Context, string) (*CompileResult, error) {
	return &CompileResult{
		AST:   s.root,
		Plan:  &domainCompiler.ExecutionPlan{PlanType: domainCompiler.PlanTypeFilter, Root: s.root},
		Valid: true,
	}, nil
}

func (s stubCompileService) GetAST(context.Context, string) (domainAST.Node, error) {
	return s.root, nil
}

func (s stubCompileService) ListFunctions(context.Context) ([]domainFunc.FunctionDefinition, error) {
	return nil, nil
}

func (s stubCompileService) GetFunction(context.Context, string) (*domainFunc.FunctionDefinition, error) {
	return nil, nil
}

func (s stubCompileService) FormulaHash(formula string) string {
	return formula
}

type capturingEvaluator struct {
	lookback int
}

func (e *capturingEvaluator) Evaluate(_ context.Context, plan *domainCompiler.ExecutionPlan, req domainEval.Request) (*domainEval.Result, error) {
	e.lookback = req.LookbackBars
	return &domainEval.Result{PlanType: plan.PlanType, Selection: &domainEval.Selection{}}, nil
}

type stubDataPort struct{}

func (stubDataPort) LoadBars(context.Context, domainEval.BarsRequest) (map[string][]series.Bar, error) {
	return nil, nil
}

func (stubDataPort) LoadFinancialsLatest(context.Context, domainEval.FinancialsRequest) (map[string]map[string]float64, error) {
	return nil, nil
}
