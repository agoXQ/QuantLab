package tests

import (
	"context"
	f "github.com/agoXQ/QuantLab/app/formula/application/formula"
	di "github.com/agoXQ/QuantLab/app/formula/domain/indicators"
	"github.com/agoXQ/QuantLab/app/formula/domain/series"
	dp "github.com/agoXQ/QuantLab/app/formula/infrastructure/dataport"
	ev "github.com/agoXQ/QuantLab/app/formula/infrastructure/evaluator"
	ind "github.com/agoXQ/QuantLab/app/formula/infrastructure/indicators"
	vars "github.com/agoXQ/QuantLab/app/formula/infrastructure/variable"
	"math"
	"testing"
	"time"
)

func TestTechnicalExtensionPublicResults(t *testing.T) {
	compiler := f.WithOHLCVCapabilities(newService())
	evaluator := f.NewEvaluatorService(compiler, ev.New(ind.NewLibrary(), vars.NewRegistry()))
	port := dp.NewInMemory()
	bars := mkBars(time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC), []float64{1, 2, 3, 4, 5, 6, 7, 8})
	port.SetBars("S", bars)
	for expression, want := range map[string]float64{
		"MACD_DIF(C,2,3,2)": 0.5, "MACD_DEA(C,2,3,2)": 0.5, "MACD_HIST(C,2,3,2)": 0,
		"TR(H,L,C)": 1, "ATR(H,L,C,3)": 1, "BOLL_MID(C,3,2)": 7, "BOLL_UP(C,3,2)": 9, "BOLL_DOWN(C,3,2)": 5,
	} {
		result, err := evaluator.Evaluate(context.Background(), f.EvaluateRequest{Formula: expression, Universe: []string{"S"}, AsOfDate: bars[7].Timestamp, LookbackBars: 60, DataPort: port})
		if err != nil {
			t.Fatalf("%s: %v", expression, err)
		}
		assertRecursiveNumber(t, result.Result.Values.Values[0], want)
	}
}

func TestTrueRangeAndWilderATR(t *testing.T) {
	// Gaps make true range differ from both high-low and close-close.
	args := []di.Arg{
		di.SeriesArg(series.FromValues([]float64{10, 15, 12, 14, 13, 15})),
		di.SeriesArg(series.FromValues([]float64{8, 13, 10, 11, 12, 11})),
		di.SeriesArg(series.FromValues([]float64{9, 14, 11, 13, 12, 14})),
	}
	tr, err := indicatorLib(t, "TR")(args)
	if err != nil {
		t.Fatal(err)
	}
	expected := []float64{math.NaN(), 6, 4, 3, 1, 4}
	for i, want := range expected {
		if math.IsNaN(want) {
			if !math.IsNaN(tr.At(i)) {
				t.Fatal("first bar must wait for previous close")
			}
		} else {
			assertRecursiveNumber(t, tr.At(i), want)
		}
	}
	atr, err := indicatorLib(t, "ATR")(append(args, di.NumberArg(3)))
	if err != nil {
		t.Fatal(err)
	}
	if !math.IsNaN(atr.At(2)) {
		t.Fatal("ATR must warm up three valid true ranges")
	}
	assertRecursiveNumber(t, atr.At(3), 13.0/3)
	assertRecursiveNumber(t, atr.At(4), 29.0/9)
	assertRecursiveNumber(t, atr.At(5), 94.0/27)
}
