package tests

import (
	"context"
	"math"
	"testing"
	"time"

	f "github.com/agoXQ/QuantLab/app/formula/application/formula"
	data "github.com/agoXQ/QuantLab/app/formula/infrastructure/dataport"
	ev "github.com/agoXQ/QuantLab/app/formula/infrastructure/evaluator"
	ind "github.com/agoXQ/QuantLab/app/formula/infrastructure/indicators"
	vars "github.com/agoXQ/QuantLab/app/formula/infrastructure/variable"
)

func TestTDXDailyState(t *testing.T) {
	compiler := f.WithOHLCVCapabilities(newService())
	evaluator := f.NewEvaluatorService(compiler, ev.New(ind.NewLibrary(), vars.NewRegistry()))
	port := data.NewInMemory()
	bars := mkBars(time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC), []float64{10, 12, 14, 14, 13, 11, 15, 16})
	for i := range bars {
		bars[i].High++
		bars[i].Low--
	}
	bars[5].Low = 8
	port.SetBars("S", bars)
	for _, tc := range []struct {
		expr string
		day  int
		want float64
	}{
		{"UPDOWN(C)", 0, math.NaN()},
		{"UPDOWN(C)", 3, 0},
		{"UPDOWN(C)", 4, -1},
		{"UPNDAY(C,2)", 2, 1},
		{"UPNDAY(C,2)", 3, 0},
		{"DOWNNDAY(C,2)", 5, 1},
		{"NDAY(C,11,2)", 2, 1},
		{"EXISTR(C=14,3,1)", 5, 1},
		{"LAST(C>11,3,1)", 5, 1},
		{"ISVALID(REF(C,1))", 0, 0},
		{"ISVALID(REF(C,1))", 1, 1},
		{"IFN(C>12,5,10)", 2, 10},
		{"IFN(C>12,5,10)", 1, 5},
		{"VALUEWHEN(C=14,C)", 1, math.NaN()},
		{"VALUEWHEN(C=14,C)", 5, 14},
		{"TMA(C,0.5,0.25)", 1, 8},
		{"MEMA(C,2)", 2, 12.5},
		{"EXPMA(C,3)", 2, 12.5},
		{"EMA(C,3)", 0, 10},
		{"EXPMEMA(C,3)", 1, math.NaN()},
		{"EXPMEMA(C,3)", 2, 12},
		{"DMA(C,0.25)", 2, 11.375},
		{"AMA(C,0.25)", 2, 11.375},
		{"SARTURN(3,2,20)", 1, math.NaN()},
		{"SAR(3,2,20)", 2, 9},
		{"SARTURN(3,2,20)", 5, -1},
		{"SARTURN(3,2,20)", 6, 1},
		{"FILTER(C>0,0)", 0, 1},
		{"FILTER(C>0,0)", 5, 0},
		{"FILTER(C>0,2)", 3, 1},
		{"TFILTER(C>=12,C>=12,0)", 1, 1},
		{"TFILTER(C>=12,C>=12,0)", 2, 2},
		{"TTFILTER(C=12,C=14,C=14 OR C=11,C>=15,0)", 1, 1},
		{"TTFILTER(C=12,C=14,C=14 OR C=11,C>=15,0)", 2, 2},
		{"TTFILTER(C=12,C=14,C=14 OR C=11,C>=15,0)", 3, 3},
		{"TTFILTER(C=12,C=14,C=14 OR C=11,C>=15,0)", 5, 0},
		{"TTFILTER(C=12,C=14,C=14 OR C=11,C>=15,0)", 6, 4},
		{"TTFILTER(C=12,FALSE,C=12,FALSE,0)", 1, 0},
	} {
		t.Run(tc.expr+"/"+bars[tc.day].Timestamp.Format(time.DateOnly), func(t *testing.T) {
			req := f.EvaluateRequest{
				Formula: "REF(" + tc.expr + ",0)", FormulaProfile: "tdx_daily_v1",
				Universe: []string{"S"}, AsOfDate: bars[tc.day].Timestamp, LookbackBars: 10, DataPort: port,
			}
			res, err := evaluator.Evaluate(context.Background(), req)
			if err != nil || res.Result.Values == nil || len(res.Result.Values.Values) != 1 {
				t.Fatalf("value missing: %v (%v)", res, err)
			}
			got := res.Result.Values.Values[0]
			if math.IsNaN(got) != math.IsNaN(tc.want) || math.Abs(got-tc.want) > 1e-10 {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
		})
	}
}

func TestTDXStateWarmCacheAndTruncatedHistory(t *testing.T) {
	compiler := f.WithOHLCVCapabilities(newService())
	evaluator := f.NewEvaluatorService(compiler, ev.New(ind.NewLibrary(), vars.NewRegistry()))
	port := data.NewInMemory()
	bars := mkBars(time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC), []float64{10, 12, 14, 14, 10000})
	port.SetBars("S", bars)

	req := f.EvaluateRequest{
		Formula: "EXPMA(C,3)", FormulaProfile: "tdx_daily_v1", Universe: []string{"S"},
		AsOfDate: bars[3].Timestamp, LookbackBars: 5, DataPort: port, RuntimeCache: make(map[string]any),
	}
	for i := 0; i < 2; i++ {
		res, err := evaluator.Evaluate(context.Background(), req)
		if err != nil || res.Result.Values.Values[0] != 13.25 || len(res.Result.HistoryInsufficient) != 0 {
			t.Fatalf("iteration %d: incorrect state: %+v (%v)", i, res, err)
		}
	}
	req.LookbackBars = 1
	for i := 0; i < 2; i++ {
		res, err := evaluator.Evaluate(context.Background(), req)
		if err != nil || !math.IsNaN(res.Result.Values.Values[0]) || len(res.Result.HistoryInsufficient) != 1 {
			t.Fatalf("iteration %d: truncated history appeared valid: %+v (%v)", i, res, err)
		}
	}

	for _, tt := range []struct {
		profile string
		expect  float64
	}{
		{"quantlab_v1", math.NaN()},
		{"tdx_daily_v1", 10},
	} {
		req.Formula, req.FormulaProfile, req.AsOfDate, req.LookbackBars = "EMA(C,3)", tt.profile, bars[0].Timestamp, 5
		res, err := evaluator.Evaluate(context.Background(), req)
		if err != nil {
			t.Fatal(err)
		}
		got := res.Result.Values.Values[0]
		if got != tt.expect && !(math.IsNaN(got) && math.IsNaN(tt.expect)) {
			t.Fatalf("%s EMA seed: got %v, want %v", tt.profile, got, tt.expect)
		}
	}
}
