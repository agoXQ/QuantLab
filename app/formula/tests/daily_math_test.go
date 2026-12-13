package tests

import (
	"context"
	"fmt"
	"math"
	"strings"
	"testing"
	"time"

	f "github.com/agoXQ/QuantLab/app/formula/application/formula"
	"github.com/agoXQ/QuantLab/app/formula/domain/variable"
	data "github.com/agoXQ/QuantLab/app/formula/infrastructure/dataport"
	ev "github.com/agoXQ/QuantLab/app/formula/infrastructure/evaluator"
	ind "github.com/agoXQ/QuantLab/app/formula/infrastructure/indicators"
	vars "github.com/agoXQ/QuantLab/app/formula/infrastructure/variable"
	"github.com/agoXQ/QuantLab/pkg/formulaprofile"
)

func TestTDXDailyMath(t *testing.T) {
	compiler := f.WithDailyFieldsCapabilities(newService())
	evaluator := f.NewEvaluatorService(compiler, ev.New(ind.NewLibrary(), vars.NewRegistry()))
	port := data.NewInMemory()
	day := time.Date(2026, 12, 11, 0, 0, 0, 0, time.UTC)
	bars := mkBars(day.AddDate(0, 0, -1), []float64{10.05, 15})
	bars[1].Amount = 1250000
	bars[1].DailyFields = map[string]float64{variable.DailyUpperLimit: 12.56, variable.DailyLowerLimit: 7.54}
	port.SetBars("S", bars)

	for _, test := range []struct {
		expression string
		want       float64
	}{
		{"DATE", 1261211}, {"AMO", 1250000}, {"AMOUNT", 1250000},
		{"REVERSE(C)", -15}, {"RANGE(C,10,15)", 0}, {"RANGE(C,10,16)", 1},
		{"BETWEEN(C,15,10)", 1}, {"BETWEEN(C,16,20)", 0},
		{"MAX6(1,2,3,4,C,6)", 15}, {"MIN6(1,2,3,4,C,-6)", -6},
		{"ACOS(0)", math.Pi / 2}, {"ASIN(1)", math.Pi / 2}, {"ATAN(1)", math.Pi / 4},
		{"COS(0)", 1}, {"SIN(0)", 0}, {"TAN(0)", 0},
		{"EXP(1)", math.E}, {"LN(1)", 0}, {"LOG(100)", 2}, {"SQRT(C+1)", 4},
		{"MAX6(POW(2,3),C,1,2,3,4)", 15}, {"POW(2,3)", 8}, {"CEILING(-1.25)", -1}, {"FLOOR(-1.25)", -2},
		{"INTPART(-1.25)", -1}, {"FRACPART(-1.25)", -0.25},
		{"ROUND(-1.5)", -2}, {"ROUND2(1.005,2)", 1.01}, {"ROUND2(-1.005,2)", -1.01},
		{"ZTPRICE(REF(C,1),0.1)", 11.06}, {"DTPRICE(REF(C,1),0.1)", 9.05},
		{"DYNAINFO(26)", 12.56}, {"DYNAINFO(27)", 7.54},
		{"SQRT(-1)", math.NaN()}, {"LOG(0)", math.NaN()}, {"EXP(1000)", math.NaN()},
		{"ROUND2(C,1.5)", math.NaN()}, {"ZTPRICE(-1,0.1)", math.NaN()},
	} {
		t.Run(test.expression, func(t *testing.T) {
			res, err := evaluator.Evaluate(context.Background(), f.EvaluateRequest{
				Formula: "VAL := " + test.expression + "; VAL", FormulaProfile: "tdx_daily_v1", Universe: []string{"S"},
				AsOfDate: day, LookbackBars: 2, DataPort: numberedDailyPort{port},
			})
			if err != nil {
				t.Fatal(err)
			}
			if res.Result.Values == nil || len(res.Result.Values.Values) != 1 {
				t.Fatalf("expected a value result, got %+v", res.Result)
			}
			got := res.Result.Values.Values[0]
			if math.IsNaN(got) != math.IsNaN(test.want) || math.Abs(got-test.want) > 1e-10 {
				t.Fatalf("got %v, want %v", got, test.want)
			}
		})
	}
	res, err := evaluator.Evaluate(context.Background(), f.EvaluateRequest{
		Formula: "DATE := C; AMO := DATE+1; ABS(AMO)", Universe: []string{"S"},
		AsOfDate: day, LookbackBars: 2, DataPort: numberedDailyPort{port},
	})
	if err != nil || res.Result.Values == nil || len(res.Result.Values.Values) != 1 || res.Result.Values.Values[0] != 16 {
		t.Fatalf("existing user variables changed: %v, %v", res, err)
	}
}

func TestConcurrentDailyProfileCompilation(t *testing.T) {
	compiler := f.WithDailyFieldsCapabilities(newService())
	tdxContext, err := formulaprofile.With(context.Background(), "tdx_daily_v1")
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 24; i++ {
		t.Run(fmt.Sprintf("compile_%d", i), func(t *testing.T) {
			t.Parallel()
			ctx, expression := context.Background(), "DATE := C; AMO := DATE; AMO"
			want := "AMO"
			if i%2 == 0 {
				ctx, expression, want = tdxContext, "DATE + AMO", "DATE()"
			}
			got, err := compiler.Compile(ctx, expression)
			if err != nil || !got.Valid || !strings.Contains(got.AST.String(), want) {
				t.Fatalf("profile compilation differed for %q: %v (%v)", expression, got, err)
			}
		})
	}
}

func TestTDXPriceVolumeCompatibilityFixture(t *testing.T) {
	engine := f.WithOHLCVCapabilities(newService())
	evaluator := f.NewEvaluatorService(engine, ev.New(ind.NewLibrary(), vars.NewRegistry()))
	port := data.NewInMemory()
	bars := mkBars(time.Date(2025, 6, 2, 0, 0, 0, 0, time.UTC), []float64{10, 12, 9, 13})
	for i := range bars {
		bars[i].Open = 10
	}
	bars[3].High, bars[3].Low = 16, 12 // Previous close is 9, so the true range is 7.
	port.SetBars("S", bars)
	for _, tc := range []struct {
		expr string
		want float64
	}{
		{"TR(H,L,C)", 7}, {"SMA(C,3,1)", 299.0 / 27}, {"EMA(C,3)", 11.5}, {"WMA(C,3)", 11.5},
		{"CROSS(C,O)", 1}, {"EXIST(C>O,2)", 1}, {"EVERY(C>O,2)", 0}, {"NOT(C>O)", 0},
		{"MAX(C,O)", 13}, {"MIN(C,O)", 10}, {"ABS(C-O)", 3},
	} {
		t.Run(tc.expr, func(t *testing.T) {
			res, err := evaluator.Evaluate(context.Background(), f.EvaluateRequest{
				Formula: "REF(" + tc.expr + ",0)", FormulaProfile: "tdx_daily_v1",
				AsOfDate: bars[3].Timestamp, Universe: []string{"S"}, LookbackBars: 8, DataPort: port,
			})
			if err != nil || res.Result.Values == nil || len(res.Result.Values.Values) != 1 {
				t.Fatalf("missing numeric output: %+v (%v)", res, err)
			}
			value := res.Result.Values.Values[0]
			if math.IsNaN(value) || math.Abs(value-tc.want) > 1e-10 {
				t.Fatalf("got %v, want %v", value, tc.want)
			}
		})
	}
}
