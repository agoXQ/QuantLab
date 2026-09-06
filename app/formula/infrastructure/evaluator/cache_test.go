package evaluator

import (
	"context"
	"sync"
	"testing"
	"time"

	domainAST "github.com/agoXQ/QuantLab/app/formula/domain/ast"
	domainCompiler "github.com/agoXQ/QuantLab/app/formula/domain/compiler"
	domainEval "github.com/agoXQ/QuantLab/app/formula/domain/evaluator"
	domainInd "github.com/agoXQ/QuantLab/app/formula/domain/indicators"
	"github.com/agoXQ/QuantLab/app/formula/domain/series"
	infraVar "github.com/agoXQ/QuantLab/app/formula/infrastructure/variable"
)

func TestEvaluator_CachesDuplicateFunctionCallsPerStock(t *testing.T) {
	library := &countingLibrary{}
	eval := New(library, infraVar.NewRegistry())
	plan := &domainCompiler.ExecutionPlan{
		PlanType: domainCompiler.PlanTypeFilter,
		Root: &domainAST.BinaryExpression{
			Left: &domainAST.BinaryExpression{
				Left:     maCloseCall(),
				Operator: "+",
				Right:    maCloseCall(),
			},
			Operator: ">",
			Right:    &domainAST.NumberLiteral{Value: 0},
		},
	}

	_, err := eval.Evaluate(WithDataPort(context.Background(), fixedBarsPort{}), plan, domainEval.Request{
		Universe:     []string{"000001.SZ"},
		AsOfDate:     testAsOf,
		LookbackBars: 3,
	})
	if err != nil {
		t.Fatalf("Evaluate failed: %v", err)
	}
	if got := library.calls("MA"); got != 1 {
		t.Fatalf("expected duplicate MA call to be cached, got %d calls", got)
	}
}

func TestEvaluator_DoesNotReuseFunctionCacheAfterAssignmentChange(t *testing.T) {
	library := &countingLibrary{}
	eval := New(library, infraVar.NewRegistry())
	plan := &domainCompiler.ExecutionPlan{
		PlanType: domainCompiler.PlanTypeValue,
		Root: &domainAST.Program{Statements: []domainAST.Node{
			&domainAST.Assignment{Name: "X", Value: &domainAST.Identifier{Name: "CLOSE"}},
			maXCall(),
			&domainAST.Assignment{Name: "X", Value: &domainAST.Identifier{Name: "OPEN"}},
			maXCall(),
		}},
	}

	_, err := eval.Evaluate(WithDataPort(context.Background(), fixedBarsPort{}), plan, domainEval.Request{
		Universe:     []string{"000001.SZ"},
		AsOfDate:     testAsOf,
		LookbackBars: 3,
	})
	if err != nil {
		t.Fatalf("Evaluate failed: %v", err)
	}
	if got := library.calls("MA"); got != 2 {
		t.Fatalf("expected reassignment to invalidate cache key, got %d calls", got)
	}
}

func TestEvaluator_SharesFunctionCacheAcrossEvaluations(t *testing.T) {
	library := &countingLibrary{}
	eval := New(library, infraVar.NewRegistry())
	plan := &domainCompiler.ExecutionPlan{
		PlanType: domainCompiler.PlanTypeFilter,
		Root: &domainAST.BinaryExpression{
			Left:     maCloseCall(),
			Operator: ">",
			Right:    &domainAST.NumberLiteral{Value: 0},
		},
	}
	runtimeCache := map[string]any{}
	req := domainEval.Request{
		Universe:     []string{"000001.SZ"},
		AsOfDate:     testAsOf,
		LookbackBars: 3,
		RuntimeCache: runtimeCache,
	}

	if _, err := eval.Evaluate(WithDataPort(context.Background(), fixedBarsPort{}), plan, req); err != nil {
		t.Fatalf("first Evaluate failed: %v", err)
	}
	if _, err := eval.Evaluate(WithDataPort(context.Background(), fixedBarsPort{}), plan, req); err != nil {
		t.Fatalf("second Evaluate failed: %v", err)
	}
	if got := library.calls("MA"); got != 1 {
		t.Fatalf("expected MA to be shared across evaluations, got %d calls", got)
	}
}

func TestEvaluator_DoesNotShareLocalDependentCallsAcrossEvaluations(t *testing.T) {
	library := &countingLibrary{}
	eval := New(library, infraVar.NewRegistry())
	runtimeCache := map[string]any{}
	req := domainEval.Request{
		Universe:     []string{"000001.SZ"},
		AsOfDate:     testAsOf,
		LookbackBars: 3,
		RuntimeCache: runtimeCache,
	}

	closePlan := &domainCompiler.ExecutionPlan{
		PlanType: domainCompiler.PlanTypeValue,
		Root: &domainAST.Program{Statements: []domainAST.Node{
			&domainAST.Assignment{Name: "X", Value: &domainAST.Identifier{Name: "CLOSE"}},
			maXCall(),
		}},
	}
	openPlan := &domainCompiler.ExecutionPlan{
		PlanType: domainCompiler.PlanTypeValue,
		Root: &domainAST.Program{Statements: []domainAST.Node{
			&domainAST.Assignment{Name: "X", Value: &domainAST.Identifier{Name: "OPEN"}},
			maXCall(),
		}},
	}

	if _, err := eval.Evaluate(WithDataPort(context.Background(), fixedBarsPort{}), closePlan, req); err != nil {
		t.Fatalf("first Evaluate failed: %v", err)
	}
	if _, err := eval.Evaluate(WithDataPort(context.Background(), fixedBarsPort{}), openPlan, req); err != nil {
		t.Fatalf("second Evaluate failed: %v", err)
	}
	if got := library.calls("MA"); got != 2 {
		t.Fatalf("expected local-dependent calls not to be shared, got %d calls", got)
	}
}

func maCloseCall() *domainAST.FunctionCall {
	return &domainAST.FunctionCall{
		Name: "MA",
		Args: []domainAST.Node{
			&domainAST.Identifier{Name: "CLOSE"},
			&domainAST.NumberLiteral{Value: 2},
		},
	}
}

func maXCall() *domainAST.FunctionCall {
	return &domainAST.FunctionCall{
		Name: "MA",
		Args: []domainAST.Node{
			&domainAST.Identifier{Name: "X"},
			&domainAST.NumberLiteral{Value: 2},
		},
	}
}

type countingLibrary struct {
	mu     sync.Mutex
	counts map[string]int
}

func (l *countingLibrary) Get(name string) (domainInd.Indicator, bool) {
	return func(args []domainInd.Arg) (series.Series, error) {
		l.mu.Lock()
		if l.counts == nil {
			l.counts = make(map[string]int)
		}
		l.counts[name]++
		l.mu.Unlock()
		return args[0].Series, nil
	}, true
}

func (l *countingLibrary) calls(name string) int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.counts[name]
}

var testAsOf = time.Date(2026, 1, 5, 0, 0, 0, 0, time.UTC)

type fixedBarsPort struct{}

func (fixedBarsPort) LoadBars(_ context.Context, req domainEval.BarsRequest) (map[string][]series.Bar, error) {
	out := make(map[string][]series.Bar, len(req.StockCodes))
	for _, code := range req.StockCodes {
		out[code] = []series.Bar{
			{Timestamp: testAsOf.AddDate(0, 0, -2), Open: 8, High: 10, Low: 7, Close: 9},
			{Timestamp: testAsOf.AddDate(0, 0, -1), Open: 9, High: 11, Low: 8, Close: 10},
			{Timestamp: testAsOf, Open: 10, High: 12, Low: 9, Close: 11},
		}
	}
	return out, nil
}

func (fixedBarsPort) LoadFinancialsLatest(_ context.Context, req domainEval.FinancialsRequest) (map[string]map[string]float64, error) {
	return map[string]map[string]float64{}, nil
}
