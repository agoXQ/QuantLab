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
	httpHandler "github.com/agoXQ/QuantLab/app/formula/interfaces/http"
	"github.com/agoXQ/QuantLab/pkg/formulaprofile"
	"github.com/gin-gonic/gin"
)

func TestTDXRefDateAsOfAndHistory(t *testing.T) {
	compiler := f.WithOHLCVCapabilities(newService())
	evaluator := f.NewEvaluatorService(compiler, ev.New(ind.NewLibrary(), vars.NewRegistry()))
	port := data.NewInMemory()
	bars := mkBars(time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC), []float64{11, 13, 17, 19})
	bars[2].Timestamp = bars[2].Timestamp.AddDate(0, 0, 1)
	bars[3].Timestamp = bars[3].Timestamp.AddDate(0, 0, 1)
	port.SetBars("S", bars)

	for _, test := range []struct {
		formula  string
		asOf     int
		lookback int
		want     float64
	}{
		{"REFDATE(C,1261208)", 3, 3, 13},
		{"REFDATE(C,1261208)", 0, 3, math.NaN()},        // Future bar exists in storage.
		{"REFDATE(C,1261208)", 3, 1, math.NaN()},        // Reference outside loaded history.
		{"REFDATE(C,1261209)", 3, 3, math.NaN()},        // Date with no bar.
		{"REF(REFDATE(C,1261211),1)", 3, 3, math.NaN()}, // No backfill into earlier samples.
		{"REFDATE(C,DATE)", 3, 3, 19},
	} {
		req := f.EvaluateRequest{
			Formula: test.formula, FormulaProfile: "tdx_daily_v1", Universe: []string{"S"},
			AsOfDate: bars[test.asOf].Timestamp, LookbackBars: test.lookback, DataPort: port,
		}
		res, err := evaluator.Evaluate(context.Background(), req)
		if err != nil || res.Result.Values == nil || len(res.Result.Values.Values) != 1 {
			t.Fatalf("%+v: value missing: %v (%v)", test, res, err)
		}
		got := res.Result.Values.Values[0]
		if got != test.want && !(math.IsNaN(got) && math.IsNaN(test.want)) {
			t.Fatalf("%+v: got %v", test, got)
		}
	}
}

func TestTDXDailyWindows(t *testing.T) {
	compiler := f.WithOHLCVCapabilities(newService())
	evaluator := f.NewEvaluatorService(compiler, ev.New(ind.NewLibrary(), vars.NewRegistry()))
	port := data.NewInMemory()
	bars := mkBars(time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC), []float64{8, 0, 12, 12, 9, 10})
	port.SetBars("S", bars)
	for _, tc := range []struct {
		expr string
		i    int
		want float64
	}{
		{"TFILT(C,1261208,0,1261210,0)", 3, 12},
		{"TFILT(C,1261208,0,1261210,0)", 5, math.NaN()},
		{"REFV(C,C-C+2)", 5, 12},
		{"REFV(C,2)", 0, math.NaN()},
		{"BARSLASTS(C>=12,C-C+2)", 5, 3},
		{"BARSSINCEN(C>=12,3)", 5, 2},
		{"BARSSINCE(C>=12)", 5, 3},
		{"BARSLASTCOUNT(C>=12)", 3, 2},
		{"BARSLASTCOUNT(C>=12)", 5, 0},
		{"HOD(C,5)", 5, 3},
		{"LOD(C,4)", 3, 3},
		{"HHVLLV(C,0,3,1)", 5, 12},
		{"HHVLLV(C,1,3,1)", 5, 9},
		{"MULAR(C,2)", 5, 90},
		{"MULAR(C,0)", 5, 0},
		{"SUMBARS(C,19)", 5, 2},
		{"SUMBARS(C,500)", 5, 6},
		{"SUMBARSX(C,500)", 5, math.NaN()},
		{"SUMBARSX(C,19)", 5, 2},
		{"TOPRANGE(C)", 5, 2},
		{"LOWRANGE(C)", 5, 1},
		{"FINDHIGH(C,C-C+1,3,2)", 5, 12},
		{"FINDHIGHBARS(C,1,3,2)", 5, 3},
		{"FINDLOW(C,1,3,1)", 5, 9},
		{"FINDLOWBARS(C,1,3,1)", 5, 1},
		{"HHV(C,0)", 5, 12},
		{"HHV(C,C-C+2)", 5, 10},
		{"TFILT(C,1261208,0,1261210,0)", 2, math.NaN()},
		{"HHVBARS(C,0)", 5, 2},
		{"LLV(C,0)", 5, 0},
		{"LLVBARS(C,0)", 5, 4},
		{"SUM(C,0)", 5, 51},
	} {
		t.Run(tc.expr+"/"+bars[tc.i].Timestamp.Format(time.DateOnly), func(t *testing.T) {
			req := f.EvaluateRequest{
				Formula: tc.expr, FormulaProfile: "tdx_daily_v1", Universe: []string{"S"},
				AsOfDate: bars[tc.i].Timestamp, LookbackBars: 6, DataPort: port,
			}
			res, err := evaluator.Evaluate(context.Background(), req)
			if err != nil || res.Result.Values == nil || len(res.Result.Values.Values) != 1 {
				t.Fatalf("value missing: %v (%v)", res, err)
			}
			got := res.Result.Values.Values[0]
			if got != tc.want && !(math.IsNaN(got) && math.IsNaN(tc.want)) {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
		})
	}
}

func TestTDXWindowCompileBoundaries(t *testing.T) {
	compiler := f.WithOHLCVCapabilities(newService())
	tdx, err := formulaprofile.With(context.Background(), "tdx_daily_v1")
	if err != nil {
		t.Fatal(err)
	}
	for _, expr := range []string{
		"TFILT(C,1261208,930,1261210,0)",
		"TFILT(C,1261232,0,1261210,0)",
		"TFILT(C,1261210,0,1261208,0)",
		"TFILT(C,DATE,0,1261210,0)",
		"REFV(C,-1)",
		"BARSSINCEN(C>0,C)",
		"BARSLASTS(C>0,1,2)",
	} {
		res, err := compiler.Compile(tdx, expr)
		if err != nil || res == nil || res.Valid {
			t.Errorf("expected compile-time rejection for %s: %+v (%v)", expr, res, err)
		}
	}
	legacy, err := compiler.Compile(context.Background(), "HOD(C,2)")
	if err != nil || legacy == nil || legacy.Valid {
		t.Fatalf("legacy catalog unexpectedly accepted HOD: %+v (%v)", legacy, err)
	}
}

func TestTDXWindowHistoryTruncation(t *testing.T) {
	compiler := f.WithOHLCVCapabilities(newService())
	evaluator := f.NewEvaluatorService(compiler, ev.New(ind.NewLibrary(), vars.NewRegistry()))
	port := data.NewInMemory()
	bars := mkBars(time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC), []float64{8, 0, 12, 12, 9, 10})
	port.SetBars("S", bars)
	for _, tt := range []struct {
		formula    string
		want       float64
		incomplete bool
	}{
		{"SUM(C,0)", math.NaN(), true},
		{"REFDATE(C,1261207)", math.NaN(), true},
		{"REFV(C,4)", math.NaN(), true},
		{"SUM(C,2)", 19, false},
		{"BARSLASTS(C>20,1)", math.NaN(), true},
		{"BARSLASTCOUNT(C>8)", math.NaN(), true},
		{"SUMBARS(C,500)", math.NaN(), true},
		{"SUMBARS(C,19)", 2, false},
	} {
		res, err := evaluator.Evaluate(context.Background(), f.EvaluateRequest{
			Formula: tt.formula, FormulaProfile: "tdx_daily_v1", Universe: []string{"S"},
			AsOfDate: bars[len(bars)-1].Timestamp, LookbackBars: 1, DataPort: port,
		})
		if err != nil || res.Result.Values == nil {
			t.Fatalf("%s: result missing (%v)", tt.formula, err)
		}
		got := res.Result.Values.Values[0]
		if got != tt.want && !(math.IsNaN(got) && math.IsNaN(tt.want)) {
			t.Errorf("%s: got %v, want %v", tt.formula, got, tt.want)
		}
		incomplete := res.Result.HistoryInsufficient
		if (len(incomplete) == 1 && incomplete[0] == "S") != tt.incomplete {
			t.Errorf("%s: wrong coverage diagnostic %v", tt.formula, incomplete)
		}
	}
}

func TestTDXWindowHistoryTruncationHTTP(t *testing.T) {
	compiler := f.WithOHLCVCapabilities(newService())
	evaluator := f.NewEvaluatorService(compiler, ev.New(ind.NewLibrary(), vars.NewRegistry()))
	port := data.NewInMemory()
	port.SetBars("S", mkBars(time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC), []float64{8, 0, 12, 12, 9, 10}))
	router := gin.New()
	httpHandler.NewHandlerWithEvaluator(compiler, evaluator, port).RegisterRoutes(router.Group("/api/v1/formula"))
	w := executeRequest(router, "POST", "/api/v1/formula/evaluate",
		`{"formula":"SUM(C,0)","formula_profile":"tdx_daily_v1","as_of_date":"2026-12-12","lookback_bars":1,"universe":["S"]}`)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"history_insufficient":["S"]`) || !strings.Contains(w.Body.String(), `"value":null`) {
		t.Fatalf("incorrect HTTP coverage response: %d %s", w.Code, w.Body.String())
	}
	svc := f.NewScreenService(evaluator, profileSecuritySource{}, port)
	screen, err := svc.Screen(context.Background(), f.ScreenRequest{
		Formula: "SUM(C,0)>0", FormulaProfile: "tdx_daily_v1",
		AsOfDate: time.Date(2026, 12, 12, 0, 0, 0, 0, time.UTC), LookbackBars: 1,
	})
	if err != nil || len(screen.Items) != 0 || len(screen.HistoryInsufficient) != 1 {
		t.Fatalf("partial history should be diagnosed in screen results: %+v (%v)", screen, err)
	}
}

func TestTDXWindowHistoryDiagnosticSurvivesRepeatedEvaluation(t *testing.T) {
	compiler := f.WithOHLCVCapabilities(newService())
	evaluator := f.NewEvaluatorService(compiler, ev.New(ind.NewLibrary(), vars.NewRegistry()))
	port := data.NewInMemory()
	bars := mkBars(time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC), []float64{8, 0, 12, 12, 9, 10})
	port.SetBars("S", bars)
	req := f.EvaluateRequest{
		Formula: "ABS(SUM(C,0))", FormulaProfile: "tdx_daily_v1", Universe: []string{"S"},
		AsOfDate: bars[len(bars)-1].Timestamp, LookbackBars: 1, DataPort: port, RuntimeCache: make(map[string]any),
	}
	for i := 0; i < 2; i++ {
		res, err := evaluator.Evaluate(context.Background(), req)
		if err != nil || len(res.Result.HistoryInsufficient) != 1 {
			t.Fatalf("evaluation %d dropped coverage diagnostic: %+v (%v)", i+1, res, err)
		}
	}
}
