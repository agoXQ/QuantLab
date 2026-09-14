package tests

import (
	"context"
	"fmt"
	"testing"
	"time"

	appFormula "github.com/agoXQ/QuantLab/app/formula/application/formula"
	infraDataport "github.com/agoXQ/QuantLab/app/formula/infrastructure/dataport"
	infraEvaluator "github.com/agoXQ/QuantLab/app/formula/infrastructure/evaluator"
	infraInd "github.com/agoXQ/QuantLab/app/formula/infrastructure/indicators"
	infraVar "github.com/agoXQ/QuantLab/app/formula/infrastructure/variable"
)

// One full-universe evaluation, with a fresh per-day cache as in backtest.
// Data is deterministic and local: this measures computation, excluding SQL.
func BenchmarkBacktestFormulaDay(b *testing.B) {
	port := infraDataport.NewInMemory()
	start := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
	codes := make([]string, 500)
	for i := range codes {
		codes[i] = fmt.Sprintf("%06d", i)
		prices := make([]float64, 250)
		for j := range prices {
			prices[j] = 10 + float64((i+j*17)%101)/10
		}
		port.SetBars(codes[i], mkBars(start, prices))
	}
	svc := appFormula.NewEvaluatorService(newService(), infraEvaluator.New(infraInd.NewLibrary(), infraVar.NewRegistry()))
	for _, formula := range []string{
		"MA(C, 5) > MA(C, 20)",
		"HHV(C, 120) - LLV(C, 120)",
		"COUNT(C > MA(C, 20), 120)",
	} {
		b.Run(formula, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				_, err := svc.Evaluate(context.Background(), appFormula.EvaluateRequest{
					Formula: formula, Universe: codes, AsOfDate: start.AddDate(0, 0, 249),
					LookbackBars: 250, DataPort: port, RuntimeCache: map[string]any{},
				})
				if err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
