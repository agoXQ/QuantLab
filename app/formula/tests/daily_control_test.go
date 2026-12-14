package tests

import (
	"context"
	"errors"
	"math"
	"reflect"
	"testing"
	"time"

	f "github.com/agoXQ/QuantLab/app/formula/application/formula"
	"github.com/agoXQ/QuantLab/app/formula/domain/compiler"
	domainEval "github.com/agoXQ/QuantLab/app/formula/domain/evaluator"
	"github.com/agoXQ/QuantLab/app/formula/domain/series"
	"github.com/agoXQ/QuantLab/app/formula/domain/variable"
	"github.com/agoXQ/QuantLab/app/formula/infrastructure/cache"
	data "github.com/agoXQ/QuantLab/app/formula/infrastructure/dataport"
	ev "github.com/agoXQ/QuantLab/app/formula/infrastructure/evaluator"
	ind "github.com/agoXQ/QuantLab/app/formula/infrastructure/indicators"
	vars "github.com/agoXQ/QuantLab/app/formula/infrastructure/variable"
	"github.com/agoXQ/QuantLab/pkg/formulaprofile"
)

func TestTDXControlFlow(t *testing.T) {
	engine := f.WithDailyFieldsCapabilities(newService())
	svc := f.NewEvaluatorService(engine, ev.New(ind.NewLibrary(), vars.NewRegistry()))
	port := data.NewInMemory()
	bars := mkBars(time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC), []float64{12, 8, 14})
	for i := range bars {
		bars[i].Open, bars[i].High, bars[i].Low = 10, bars[i].Close+5, bars[i].Close-5
	}
	port.SetBars("S", bars)
	invalid := "REF(C,C-C-1)"
	for _, tc := range []struct {
		expr string
		day  int
		want float64
	}{
		{"IFC(TRUE, 7, " + invalid + ")", 2, 7},
		{"IFC(FALSE, " + invalid + ", 9)", 2, 9},
		{"REF(IFC(C>O,H,L),1)", 2, 13}, // Whole branch is chosen by the latest bar.
		{"REF(IFC(C>O,H,L),1)", 1, 7},
		{"IFC(REF(C,8)>0," + invalid + "," + invalid + ")", 2, math.NaN()},
		{"IFC(C>O,H,TESTSKIP(1)); L", 1, math.NaN()},
		{"IFC(C>O,H,TESTSKIP(1)); L", 2, 9},
		{"TESTSKIP(C<O); C", 2, 14}, // Earlier bearish bar cannot stop the current evaluation.
		{"TESTSKIP(C<O); C", 1, math.NaN()},
		{"9; A:=IFC(C<O,TESTSKIP(1),C); " + invalid, 1, math.NaN()},
		{"TESTSKIP(TRUE); FINANCE(1)", 2, math.NaN()},
		{"IFC(TRUE,3,FINANCE(1))", 2, 3},
		{"TESTSKIP(FALSE); 42", 2, 42},
		{"A:=FALSE AND TESTSKIP(1); 42", 2, math.NaN()},
		{"IFC(TRUE,ABS(TESTSKIP(1))," + invalid + ")", 2, math.NaN()},
	} {
		t.Run(tc.expr+"/"+bars[tc.day].Timestamp.Format(time.DateOnly), func(t *testing.T) {
			got, err := svc.Evaluate(context.Background(), f.EvaluateRequest{
				Formula: tc.expr, FormulaProfile: "tdx_daily_v1", Universe: []string{"S"},
				AsOfDate: bars[tc.day].Timestamp, LookbackBars: 20, DataPort: port,
			})
			if err != nil || got.Result.Values == nil || len(got.Result.Values.Values) != 1 {
				t.Fatalf("value missing: %+v (%v)", got, err)
			}
			val := got.Result.Values.Values[0]
			if val != tc.want && !(math.IsNaN(val) && math.IsNaN(tc.want)) {
				t.Fatalf("got %v, want %v", val, tc.want)
			}
		})
	}
}

func TestTDXControlCompile(t *testing.T) {
	engine := f.WithOHLCVCapabilities(f.NewCachedService(newService(), cache.NewMemory(time.Hour), time.Hour))
	ctx, err := formulaprofile.With(context.Background(), "tdx_daily_v1")
	if err != nil {
		t.Fatal(err)
	}
	ret, err := engine.Compile(ctx, "IFC(C>O,C>1,TESTSKIP(TRUE))")
	if err != nil || !ret.Valid || ret.Plan.PlanType != compiler.PlanTypeFilter || ret.Plan.Root.Type() != "FunctionCall" {
		t.Fatalf("missing conditional filter plan: %+v (%v)", ret, err)
	}
	for i := 0; i < 2; i++ {
		ret, err := engine.Compile(ctx, "X:=C>1; IFC(C>O,X,TESTSKIP(TRUE))")
		if err != nil || !ret.Valid || ret.Plan.PlanType != compiler.PlanTypeFilter || ret.Plan.Root.Type() != "Program" {
			t.Fatalf("local predicate lost across compile/cache: %+v (%v)", ret, err)
		}
	}
	for _, expr := range []string{"IFC(TRUE,1,REFX(C,1))", "IFC(1,2)", "IFC(1,2,3,4)", "TESTSKIP()", "TESTSKIP(1,2)"} {
		ret, err := engine.Compile(ctx, expr)
		if err != nil || ret == nil || ret.Valid {
			t.Errorf("expected compile-time rejection for %s: %+v (%v)", expr, ret, err)
		}
	}
	ret, err = engine.Compile(context.Background(), "IFC(TRUE,1,0)")
	if err != nil || !ret.Valid {
		t.Fatalf("default profile rejected IFC: %+v (%v)", ret, err)
	}
}

type controlDailyPort struct {
	*data.InMemory
	timelineReads int
	fields        []string
}

func (p *controlDailyPort) LoadDailyFieldBars(ctx context.Context, req domainEval.BarsRequest) (map[string][]series.Bar, error) {
	p.timelineReads++
	return p.LoadBars(ctx, req)
}

func (p *controlDailyPort) LoadDailyFields(_ context.Context, _ time.Time, fields []string, bars map[string][]series.Bar) error {
	p.fields = append(p.fields, fields...)
	for _, name := range fields {
		if name != variable.DailyTotalShares {
			return errors.New("unexpected read of inactive branch field")
		}
		for _, rows := range bars {
			for i := range rows {
				rows[i].DailyFields = map[string]float64{name: 8}
			}
		}
	}
	return nil
}

func TestTDXControlBatchesOnlyReachedDailyField(t *testing.T) {
	engine := f.WithDailyFieldsCapabilities(newService())
	svc := f.NewEvaluatorService(engine, ev.New(ind.NewLibrary(), vars.NewRegistry()))
	port := &controlDailyPort{InMemory: data.NewInMemory()}
	day := time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC)
	port.SetBars("A", mkBars(day, []float64{20}))
	port.SetBars("B", mkBars(day, []float64{10}))
	port.SetBars("C", mkBars(day, []float64{22}))
	port.SetBars("D", mkBars(day, []float64{1}))

	result, err := svc.Evaluate(context.Background(), f.EvaluateRequest{
		Formula:        "TESTSKIP(C<5); IFC(C>10,FINANCE(1),2); IFC(C>10,FINANCE(1),2)",
		FormulaProfile: "tdx_daily_v1", Universe: []string{"A", "B", "C", "D"}, AsOfDate: day, DataPort: port,
	})
	if err != nil || result.Result.Values == nil {
		t.Fatalf("missing result: %+v (%v)", result, err)
	}
	got := result.Result.Values
	if !reflect.DeepEqual(got.StockCodes, []string{"A", "B", "C", "D"}) ||
		len(got.Values) != 4 || got.Values[0] != 8 || got.Values[1] != 2 || got.Values[2] != 8 || !math.IsNaN(got.Values[3]) {
		t.Fatalf("incorrect per-stock flow: %+v", got)
	}
	if !reflect.DeepEqual(port.fields, []string{variable.DailyTotalShares}) || port.timelineReads != 0 {
		t.Fatalf("did not reuse the canonical date axis and batched field: reads=%d fields=%v", port.timelineReads, port.fields)
	}
	port.fields = nil

	result, err = svc.Evaluate(context.Background(), f.EvaluateRequest{
		Formula: "IFC(TRUE,FINANCE(1),FINANCE(7))", FormulaProfile: "tdx_daily_v1",
		Universe: []string{"A", "C"}, AsOfDate: day, DataPort: port,
	})
	if err != nil || result.Result.Values == nil || !reflect.DeepEqual(result.Result.Values.Values, []float64{8, 8}) {
		t.Fatalf("selected daily field was not read: %+v (%v)", result, err)
	}
	if !reflect.DeepEqual(port.fields, []string{variable.DailyTotalShares}) || port.timelineReads != 1 {
		t.Fatalf("inactive source queried or selected field reread: reads=%d fields=%v", port.timelineReads, port.fields)
	}
}
