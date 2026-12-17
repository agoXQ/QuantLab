package tests

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	f "github.com/agoXQ/QuantLab/app/formula/application/formula"
	"github.com/agoXQ/QuantLab/app/formula/domain/function"
	"github.com/agoXQ/QuantLab/app/formula/domain/library"
	cache "github.com/agoXQ/QuantLab/app/formula/infrastructure/cache"
	data "github.com/agoXQ/QuantLab/app/formula/infrastructure/dataport"
	ev "github.com/agoXQ/QuantLab/app/formula/infrastructure/evaluator"
	ind "github.com/agoXQ/QuantLab/app/formula/infrastructure/indicators"
	mem "github.com/agoXQ/QuantLab/app/formula/infrastructure/library/memory"
	vars "github.com/agoXQ/QuantLab/app/formula/infrastructure/variable"
	httpHandler "github.com/agoXQ/QuantLab/app/formula/interfaces/http"
	"github.com/gin-gonic/gin"
)

func TestOHLCVBlocksRetiredExpressionsEvenWithCachedValidation(t *testing.T) {
	ctx := context.Background()
	legacy := f.NewCachedService(newService(), cache.NewMemory(time.Hour), time.Hour)
	public := f.WithOHLCVCapabilities(legacy)
	retired := []string{"KDJ(C,9,3,3)", "ATR(C,14)", "OBV(C,V)", `TF("5m",C)`, `LAST_TF("5m",C)`, `ANY_TF("5m",C>O)`, `EVERY_TF("5m",C>O)`, "PE", "PB", "PS", "ROE", "ROA", "EPS", "RevenueGrowth", "ProfitGrowth", "MarketCap", "FloatMarketCap"}
	for _, expression := range retired {
		t.Run(expression, func(t *testing.T) {
			// Simulate a previous release populating the persistent cache.
			_, _ = legacy.Validate(ctx, expression)
			_, _ = legacy.Compile(ctx, expression)
			r, err := public.Validate(ctx, expression)
			if err != nil || r.Valid || len(r.Errors) == 0 {
				t.Fatalf("withdrawal bypass: %+v %v", r, err)
			}
			compiled, err := public.Compile(ctx, expression)
			if err != nil || compiled.Valid {
				t.Fatalf("cached compilation bypass: %+v %v", compiled, err)
			}
		})
	}
	defs, err := public.ListFunctions(ctx)
	if err != nil || len(defs) != 119+9 {
		t.Fatalf("catalog: %d %v", len(defs), err)
	}
	if def, err := public.GetFunction(ctx, "kdj"); err != nil || def != nil {
		t.Fatal("retired function details exposed")
	}
	for _, expression := range []string{"COUNT(C>O AND V>0,3)", "x := C>O AND V>0; COUNT(x,3)", "COUNT(NOT (C>O),3)", "EMA(C,20)", "SMA(C,20)", "SMA(C,20,2)", "MACD(C,12,26,9)", "RSI(C,14)", "MA(C,20)>MA(C,5) AND V>0", "COUNT(C>O,3)", "AMOUNT > 1000", "CCI(H,L,C,14)", "WR(H,L,C,14)"} {
		r, err := public.Validate(ctx, expression)
		if err != nil || !r.Valid {
			t.Fatalf("supported expression rejected: %s %+v %v", expression, r, err)
		}
	}
	for _, example := range function.ListExamples() {
		r, err := public.Validate(ctx, example.Expression)
		if err != nil || !r.Valid {
			t.Fatalf("unavailable example %s: %+v %v", example.ID, r, err)
		}
	}
}

func TestOHLCVPublicHTTPExecution(t *testing.T) {
	gin.SetMode(gin.TestMode)
	compiler := f.WithOHLCVCapabilities(newService())
	evaluator := f.NewEvaluatorService(compiler, ev.New(ind.NewLibrary(), vars.NewRegistry()))
	port := data.NewInMemory()
	port.SetBars("S", mkBars(time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC), []float64{1, 2, 3, 4}))
	router := gin.New()
	httpHandler.NewHandlerWithEvaluator(compiler, evaluator, port).RegisterRoutes(router.Group("/api/v1/formula"))
	for _, expression := range []string{"PE < 20", "ATR(C,14)", "OBV(C,V)"} {
		body, _ := json.Marshal(map[string]any{"formula": expression, "universe": []string{"S"}, "as_of_date": "2024-01-04"})
		w := executeRequest(router, "POST", "/api/v1/formula/evaluate", string(body))
		if w.Code != 400 {
			t.Fatalf("%s status=%d body=%s", expression, w.Code, w.Body.String())
		}
	}
	for _, tc := range []struct {
		expression string
		missing    bool
	}{
		{"COUNT(C>0 AND V>0,3)", false}, {"COUNT(NOT (C>10),3)", false}, {"COUNT(TRUE,3)", false}, {"EMA(C,3)", false}, {"SMA(C,3,2)", false}, {"MACD(C,2,3,2)", false}, {"RSI(C,2)", false},
		{"EMA(C,20)", false}, {"MACD(C,12,26,9)", true}, {"RSI(C,14)", true},
	} {
		body, _ := json.Marshal(map[string]any{"formula": tc.expression, "universe": []string{"S"}, "as_of_date": "2024-01-04"})
		w := executeRequest(router, "POST", "/api/v1/formula/evaluate", string(body))
		var result struct {
			Values []struct {
				Value *float64 `json:"value"`
			} `json:"values"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil || w.Code != 200 || len(result.Values) != 1 {
			t.Fatalf("%s invalid response: %d %s (%v)", tc.expression, w.Code, w.Body.String(), err)
		}
		if (result.Values[0].Value == nil) != tc.missing {
			t.Fatalf("%s unexpected warmup result: %s", tc.expression, w.Body.String())
		}
	}
	w := executeRequest(router, "POST", "/api/v1/formula/evaluate", `{"formula":"MA(C,3)>0","universe":["S"],"as_of_date":"2024-01-04"}`)
	if w.Code != 200 {
		t.Fatalf("supported execution: %d %s", w.Code, w.Body.String())
	}
}

func TestDaoShareDailyFieldCapability(t *testing.T) {
	ctx := context.Background()
	legacy := newService()
	expression := "SUM(main_net_inflow,5) > 0 AND DAILY_TURNOVER > 2"
	for _, tc := range []struct {
		compiler f.Service
		valid    bool
	}{
		{f.WithOHLCVCapabilities(legacy), false},
		{f.WithDailyFieldsCapabilities(legacy), true},
	} {
		compiled, err := tc.compiler.Compile(ctx, expression)
		if err != nil || compiled.Valid != tc.valid {
			t.Fatalf("expected validity %t: %+v (%v)", tc.valid, compiled, err)
		}
	}
}

func TestOHLCVWithdrawsSavedFormulaWithoutDeletingIt(t *testing.T) {
	ctx := context.Background()
	legacy := f.NewLibraryService(mem.NewRepository(), nil)
	old, err := legacy.CreateFormula(ctx, f.SaveFormulaRequest{OwnerID: 1, Name: "legacy", RuleType: "stock_select", Expression: "ROE > 15", Visibility: library.VisibilityPublic})
	if err != nil {
		t.Fatal(err)
	}
	public := f.WithOHLCVLibrary(legacy, f.WithOHLCVCapabilities(newService()))
	if _, err := public.PublishFormula(ctx, 1, old.ID); err == nil {
		t.Fatal("retired expression published")
	}
	items, err := public.ListFormulas(ctx, library.ListQuery{OwnerID: 1})
	if err != nil || len(items) != 1 || items[0].ValidationError == "" {
		t.Fatalf("owner cannot find the invalid expression and its diagnostic: %+v %v", items, err)
	}
	if _, err := public.GetFormula(ctx, 1, old.ID); err != nil {
		t.Fatal("saved expression deleted")
	}
	if _, err := public.GetFormula(ctx, 2, old.ID); err == nil {
		t.Fatal("retired public formula still exposed by direct ID")
	}
	if _, err := public.CreateFormula(ctx, f.SaveFormulaRequest{OwnerID: 1, Name: "bad", RuleType: "stock_select", Expression: "ROE > 15"}); err == nil {
		t.Fatal("retired expression saved")
	}
	if _, err := public.UpdateFormula(ctx, f.SaveFormulaRequest{ID: old.ID, OwnerID: 1, Name: "repaired", RuleType: "stock_select", Expression: "C>MA(C,3)"}); err != nil {
		t.Fatal(err)
	}
	items, err = public.ListFormulas(ctx, library.ListQuery{OwnerID: 1})
	if err != nil || len(items) != 1 {
		t.Fatalf("repaired formula missing: %+v %v", items, err)
	}
}
