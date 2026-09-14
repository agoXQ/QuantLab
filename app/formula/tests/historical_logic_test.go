package tests

import (
	"context"
	f "github.com/agoXQ/QuantLab/app/formula/application/formula"
	dp "github.com/agoXQ/QuantLab/app/formula/infrastructure/dataport"
	ev "github.com/agoXQ/QuantLab/app/formula/infrastructure/evaluator"
	ind "github.com/agoXQ/QuantLab/app/formula/infrastructure/indicators"
	vars "github.com/agoXQ/QuantLab/app/formula/infrastructure/variable"
	"math"
	"testing"
	"time"
)

func TestHistoricalLogicAcrossBars(t *testing.T) {
	for _, public := range []bool{false, true} {
		compiler := newService()
		if public {
			compiler = f.WithOHLCVCapabilities(compiler)
		}
		evaluator := f.NewEvaluatorService(compiler, ev.New(ind.NewLibrary(), vars.NewRegistry()))
		bars := mkBars(time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC), []float64{1, 4, 2, 5, 3})
		for i := range bars {
			bars[i].Open = 2
			bars[i].Volume = float64([]int{0, 2, 2, 0, 2}[i])
		}
		port := dp.NewInMemory()
		port.SetBars("S", bars)
		for expression, want := range map[string]float64{
			"COUNT(C>O AND V>0,5)":                2,
			"COUNT(C>O OR V>0,5)":                 4,
			"COUNT(NOT (C>O),5)":                  2,
			"x := C>O AND V>0; COUNT(x,5)":        2,
			"x := C>O; y := V>0; COUNT(x OR y,5)": 4,
			"COUNT(C>O AND TRUE,5)":               3,
			"COUNT(C>O AND FALSE,5)":              0,
			"COUNT(C>O OR TRUE,5)":                5,
			"COUNT(C>O OR FALSE,5)":               3,
			"COUNT(1>0 AND 2>1,5)":                5, "COUNT(NOT (1>0),5)": 0,
			"COUNT(TRUE,5)":              5,
			"COUNT(NOT (C>O AND V>0),5)": 3,
			"REF(C>O AND V>0,1)":         0,
			"COUNT(C>MA(C,2) AND V>0,3)": 0,
		} {
			t.Run(expression, func(t *testing.T) {
				result, err := evaluator.Evaluate(context.Background(), f.EvaluateRequest{Formula: expression, Universe: []string{"S"}, AsOfDate: bars[4].Timestamp, LookbackBars: 60, DataPort: port})
				if err != nil {
					t.Fatalf("public=%v: %v", public, err)
				}
				assertRecursiveNumber(t, result.Result.Values.Values[0], want)
			})
		}
	}
}

func TestHistoricalLogicUnknownAndSelection(t *testing.T) {
	compiler := f.WithOHLCVCapabilities(newService())
	evaluator := f.NewEvaluatorService(compiler, ev.New(ind.NewLibrary(), vars.NewRegistry()))
	bars := mkBars(time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC), []float64{1, 4, 2, 5, 3})
	for i := range bars {
		bars[i].Open = 2
		bars[i].Volume = 2
	}
	port := dp.NewInMemory()
	port.SetBars("S", bars)
	for expression, selected := range map[string]bool{
		"EVERY(C>O OR V>0,5)":                 true,
		"EVERY(C>O AND V>0,5)":                false,
		"EXIST(C>O AND V>0,5)":                true,
		"EXIST(C>10 AND V>0,5)":               false,
		"NOT (C>MA(C,20))":                    false,
		"NOT EVERY(C>MA(C,20) AND V>0,3)":     false,
		"NOT EXIST(C>MA(C,20) OR V<0,3)":      false,
		"NOT (COUNT(C>MA(C,20) AND V>0,3)>0)": false,
		"C>MA(C,20) OR TRUE":                  true,
		"C>MA(C,20) AND FALSE":                false,
	} {
		result, err := evaluator.Evaluate(context.Background(), f.EvaluateRequest{Formula: expression, Universe: []string{"S"}, AsOfDate: bars[4].Timestamp, LookbackBars: 60, DataPort: port})
		if err != nil {
			t.Fatalf("%s: %v", expression, err)
		}
		if result.Result.Selection == nil || (len(result.Result.Selection.StockCodes) > 0) != selected {
			t.Errorf("%s selected=%+v want %v", expression, result.Result.Selection, selected)
		}
	}
	for _, expression := range []string{"COUNT(NOT (C>MA(C,20)),3)", "REF(NOT (C>MA(C,20)),1)"} {
		result, err := evaluator.Evaluate(context.Background(), f.EvaluateRequest{Formula: expression, Universe: []string{"S"}, AsOfDate: bars[4].Timestamp, LookbackBars: 60, DataPort: port})
		if err != nil {
			t.Fatal(err)
		}
		if !math.IsNaN(result.Result.Values.Values[0]) {
			t.Errorf("%s must remain unknown", expression)
		}
	}
}
