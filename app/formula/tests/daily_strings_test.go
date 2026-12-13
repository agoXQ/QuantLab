package tests

import (
	"context"
	"math"
	"net/http"
	"strings"
	"testing"
	"time"

	f "github.com/agoXQ/QuantLab/app/formula/application/formula"
	data "github.com/agoXQ/QuantLab/app/formula/infrastructure/dataport"
	ev "github.com/agoXQ/QuantLab/app/formula/infrastructure/evaluator"
	ind "github.com/agoXQ/QuantLab/app/formula/infrastructure/indicators"
	vars "github.com/agoXQ/QuantLab/app/formula/infrastructure/variable"
	formulaHTTP "github.com/agoXQ/QuantLab/app/formula/interfaces/http"
	"github.com/agoXQ/QuantLab/pkg/formulaprofile"
	"github.com/gin-gonic/gin"
)

func TestTDXStringFunctions(t *testing.T) {
	engine := f.WithOHLCVCapabilities(newService())
	svc := f.NewEvaluatorService(engine, ev.New(ind.NewLibrary(), vars.NewRegistry()))
	port := data.NewInMemory()
	bars := mkBars(time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC), []float64{11, 20.125, 30.375})
	port.SetBars("S", bars)
	for _, tc := range []struct {
		expr string
		day  int
		want float64
	}{
		{"STRLEN('通达信')", 2, 6},
		{"STRLEN(STRCAT('A','股'))", 2, 3},
		{"STRLEN(STRCAT6('上','海','','A','股','!'))", 2, 8},
		{"STRLEN(STRSPACE('中'))", 2, 3},
		{"STRLEN(SUBSTR('A通达信',2,4))", 2, 4},
		{"STRLEN(SUBSTR('A通达信',3,2))", 2, math.NaN()},
		{"STRLEN(SUBSTR('A',2,1))", 2, 0},
		{"STR2CON(CON2STR(C,2))", 1, 20.13},
		{"STR2CON(CON2STR(C,2))", 2, 30.38},
		{"STR2CON('bad')", 2, math.NaN()},
		{"STR2CON('NaN')", 2, math.NaN()},
		{"STR2CON('')", 2, math.NaN()},
		{"STRLEN('')", 2, 0},
		{"STRLEN(IFC(REF(C,5)>0,'A','B'))", 2, math.NaN()},
		{"REF(STR2CON('2'),1)", 2, 2},
		{"STR2CON(REF(VAR2STR(C,1),1))", 2, 20.1},
		{"STR2CON(REF(VAR2STR(C,1),1))", 1, 11},
		{"STR2CON(REF(VAR2STR(C,1),1))", 0, math.NaN()},
		{"STR2CON(VARCAT(VAR2STR(C,0),'0'))", 2, 300},
		{"STR2CON(VARCAT6('1','0','','.','2','5'))", 2, 10.25},
	} {
		t.Run(tc.expr+"/"+bars[tc.day].Timestamp.Format(time.DateOnly), func(t *testing.T) {
			req := f.EvaluateRequest{Formula: tc.expr, FormulaProfile: "tdx_daily_v1",
				Universe: []string{"S"}, AsOfDate: bars[tc.day].Timestamp, LookbackBars: 8, DataPort: port}
			res, err := svc.Evaluate(context.Background(), req)
			if err != nil || res.Result.Values == nil || len(res.Result.Values.Values) != 1 {
				t.Fatalf("numeric output missing: %+v (%v)", res, err)
			}
			got := res.Result.Values.Values[0]
			if got != tc.want && !(math.IsNaN(got) && math.IsNaN(tc.want)) {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
		})
	}
	for _, expr := range []string{
		"STRCMP(STRCAT('多头','开仓'),'多头开仓')",
		"FINDSTR(VARCAT('价格:',VAR2STR(C,1)),'30.4')",
		"S:=VAR2STR(C,1); REF(S,1) = '20.1'",
		"STRCMP('','')",
	} {
		res, err := svc.Evaluate(context.Background(), f.EvaluateRequest{Formula: expr, FormulaProfile: "tdx_daily_v1",
			Universe: []string{"S"}, AsOfDate: bars[2].Timestamp, LookbackBars: 8, DataPort: port})
		if err != nil || res.Result.Selection == nil || len(res.Result.Selection.StockCodes) != 1 {
			t.Fatalf("%s failed to select: %+v (%v)", expr, res, err)
		}
	}
	cctx, _ := formulaprofile.With(context.Background(), "tdx_daily_v1")
	for _, expr := range []string{"S:='中文'; S + 1", "STRCAT(1,'A')", "STRLEN('A','B')", "'A' = 0"} {
		got, err := engine.Compile(cctx, expr)
		if err != nil || got.Valid {
			t.Errorf("expected rejection of %s: %+v (%v)", expr, got, err)
		}
	}
}

func TestTDXStringHTTPEmptyUnknownAndConversionWarning(t *testing.T) {
	engine := f.WithOHLCVCapabilities(newService())
	svc := f.NewEvaluatorService(engine, ev.New(ind.NewLibrary(), vars.NewRegistry()))
	port := data.NewInMemory()
	port.SetBars("S", mkBars(time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC), []float64{11, 13}))
	router := gin.New()
	formulaHTTP.NewHandlerWithEvaluator(engine, svc, port).RegisterRoutes(router.Group("/api/v1/formula"))
	for _, tc := range []struct{ formula, want string }{
		{"STRCAT('','')", `"string_values":[{"stock_code":"S","value":""}]`},
		{"SUBSTR('通达信',3,2)", `"string_values":[{"stock_code":"S","value":"达"}]`},
		{"REF(VAR2STR(C,1),2)", `"string_values":[{"stock_code":"S","value":null}]`},
		{"ABS(STR2CON('not-a-number'))", `"string_conversion_failed":["S"]`},
	} {
		w := executeRequest(router, "POST", "/api/v1/formula/evaluate", `{"formula":"`+tc.formula+`","formula_profile":"tdx_daily_v1","universe":["S"],"as_of_date":"2026-12-08"}`)
		if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), tc.want) {
			t.Errorf("%s: incorrect response %d %s", tc.formula, w.Code, w.Body.String())
		}
	}
}

func TestTDXStringConversionDiagnosticsSurviveCache(t *testing.T) {
	engine := f.WithOHLCVCapabilities(newService())
	svc := f.NewEvaluatorService(engine, ev.New(ind.NewLibrary(), vars.NewRegistry()))
	port := data.NewInMemory()
	asOf := time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC)
	port.SetBars("S", mkBars(asOf, []float64{11}))
	req := f.EvaluateRequest{
		Formula: "NOT(ABS(STR2CON('bad')) > 0)", FormulaProfile: "tdx_daily_v1",
		Universe: []string{"S"}, AsOfDate: asOf, DataPort: port, RuntimeCache: make(map[string]any),
	}
	for i := 0; i < 2; i++ {
		res, err := svc.Evaluate(context.Background(), req)
		if err != nil || res.Result.Selection == nil || len(res.Result.Selection.StockCodes) != 0 ||
			len(res.Result.StringConversionFailed) != 1 || res.Result.StringConversionFailed[0] != "S" {
			t.Fatalf("call %d: failed conversion should be unknown and diagnosed: %+v (%v)", i, res, err)
		}
	}
	req.Formula = "STRCMP(REF(VAR2STR(C,0),1),'')"
	res, err := svc.Evaluate(context.Background(), req)
	if err != nil || res.Result.Selection == nil || len(res.Result.Selection.StockCodes) != 0 ||
		len(res.Result.StringConversionFailed) != 0 {
		t.Fatalf("missing string should remain unknown: %+v (%v)", res, err)
	}
}
