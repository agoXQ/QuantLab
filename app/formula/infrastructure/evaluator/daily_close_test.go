package evaluator

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/agoXQ/QuantLab/app/formula/domain/ast"
	"github.com/agoXQ/QuantLab/app/formula/domain/compiler"
	eval "github.com/agoXQ/QuantLab/app/formula/domain/evaluator"
	"github.com/agoXQ/QuantLab/app/formula/domain/series"
	"github.com/agoXQ/QuantLab/app/formula/infrastructure/indicators"
	"github.com/agoXQ/QuantLab/app/formula/infrastructure/variable"
	"github.com/agoXQ/QuantLab/pkg/formulaprofile"
)

type closeProbe struct {
	fixedBarsPort
	memo   *eval.DailyMeanColumn
	calls  int
	cancel context.CancelFunc
}

func (p *closeProbe) DailyClose(req eval.BarsRequest, code string) series.Samples {
	p.calls++
	if p.cancel != nil {
		p.cancel()
	}
	return series.FromValues([]float64{9, 10, 11})
}
func (p *closeProbe) MeanColumn(req eval.BarsRequest, n int) *eval.DailyMeanColumn { return p.memo }

func TestDailyCloseCaps(t *testing.T) {
	ctx, err := formulaprofile.With(t.Context(), "tdx_daily_v1")
	if err != nil {
		t.Fatal(err)
	}
	ctx = eval.WithDailySnapshot(ctx, "35")
	p := &closeProbe{}
	ctx = WithDataPort(ctx, p)
	plan := &compiler.ExecutionPlan{PlanType: compiler.PlanTypeFilter, Root: &ast.BinaryExpression{Left: maCloseCall(), Operator: ">", Right: &ast.NumberLiteral{Value: 10.7}}}
	req := eval.Request{Universe: []string{"Z", "A"}, AsOfDate: testAsOf, LookbackBars: 3}
	e := New(indicators.NewLibrary(), variable.NewRegistry()).(*evaluator)
	req.Screen = true
	ref, err := e.Evaluate(ctx, plan, req)
	if err != nil || p.calls != 0 || len(ref.Selection.StockCodes) != 0 {
		t.Fatalf("screen %+v, %v", ref, err)
	}
	req.Screen = false
	captured := 0
	_, err = e.evaluate(ctx, plan, req, func(code string, bars []series.Bar, v value) error {
		if len(bars) != 3 || v.kind != valueKindSeries || v.ser.Len() != 3 {
			t.Fatal("missing series capture")
		}
		captured++
		return nil
	})
	if err != nil || captured != 2 || p.calls != 0 {
		t.Fatalf("capture %d, %v", captured, err)
	}
	alternate := &countingLibrary{}
	custom, err := New(alternate, variable.NewRegistry()).Evaluate(ctx, plan, req)
	if err != nil || p.calls != 0 || alternate.calls("MA") != 2 || len(custom.Selection.StockCodes) != 2 {
		t.Fatalf("custom binding %+v, %v", custom, err)
	}

	p.memo = &eval.DailyMeanColumn{Values: make([]float64, 2)}
	canceled, cancel := context.WithCancel(ctx)
	p.cancel = cancel
	if _, err = e.Evaluate(canceled, plan, req); !errors.Is(err, context.Canceled) || p.calls != 1 || p.memo.Ready {
		t.Fatalf("partial publication %+v, %v", p.memo, err)
	}
	p.cancel = nil
	got, err := e.Evaluate(ctx, plan, req)
	if err != nil || !reflect.DeepEqual(got, ref) || !p.memo.Ready || got.DailySnapshotID != "35" {
		t.Fatalf("got %+v, want %+v, %v", got, ref, err)
	}
}
