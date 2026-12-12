package svc

import (
	"context"
	"testing"
	"time"

	domexec "github.com/agoXQ/QuantLab/app/backtest/domain/executor"
	dommarket "github.com/agoXQ/QuantLab/app/backtest/domain/marketdata"
	"github.com/agoXQ/QuantLab/app/backtest/infrastructure/strategy"
	f "github.com/agoXQ/QuantLab/app/formula/application/formula"
	domainEval "github.com/agoXQ/QuantLab/app/formula/domain/evaluator"
	"github.com/agoXQ/QuantLab/app/formula/domain/series"
	"github.com/agoXQ/QuantLab/app/formula/infrastructure/dataport"
)

func TestBacktestFormulaStackEnforcesPublicCapabilities(t *testing.T) {
	compiler, evaluator := buildFormulaStackWithDailyFields(false)
	ctx := context.Background()
	for _, expression := range []string{"ROE > 15", "ATR(C,14)", "OBV(C,V)", `TF("5m",C)`} {
		compiled, err := compiler.Compile(ctx, expression)
		if err != nil || compiled.Valid {
			t.Fatalf("compiler accepted %s: %+v %v", expression, compiled, err)
		}
		_, err = evaluator.Evaluate(ctx, f.EvaluateRequest{Formula: expression, Universe: []string{"S"}, AsOfDate: time.Now(), DataPort: dataport.NewInMemory()})
		if err == nil {
			t.Fatalf("backtest evaluated retired formula %s", expression)
		}
	}
	for _, expression := range []string{"EMA(C,20)", "SMA(C,20,2)", "MACD(C,12,26,9)", "RSI(C,14)", "ATR(H,L,C,14)", "TR(H,L,C)", "MACD_DIF(C,12,26,9)", "MACD_DEA(C,12,26,9)", "MACD_HIST(C,12,26,9)", "BOLL_UP(C,20,2)", "BOLL_MID(C,20,2)", "BOLL_DOWN(C,20,2)"} {
		compiled, err := compiler.Compile(ctx, expression)
		if err != nil || !compiled.Valid {
			t.Fatalf("restored expression rejected: %s %+v %v", expression, compiled, err)
		}
	}
	compiled, err := compiler.Compile(ctx, "C > MA(C,20) AND VOL > 0 AND AMOUNT > 100")
	if err != nil || !compiled.Valid {
		t.Fatalf("OHLCV expression rejected: %+v %v", compiled, err)
	}
}

func TestBacktestStackEvaluatesHistoricalCombinations(t *testing.T) {
	_, evaluator := buildFormulaStackWithDailyFields(false)
	port := dataport.NewInMemory()
	start := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
	bars := make([]series.Bar, 5)
	for i, c := range []float64{1, 4, 2, 5, 3} {
		bars[i] = series.Bar{Timestamp: start.AddDate(0, 0, i), Open: 2, High: c, Low: c, Close: c, Volume: float64([]int{0, 2, 2, 0, 2}[i])}
	}
	port.SetBars("S", bars)
	for expression, want := range map[string]bool{
		"COUNT(C>O AND V>0,5)>=2":         true,
		"x := C>O AND V>0; COUNT(x,5)>=3": false,
		"EVERY(C>O OR V>0,5)":             false,
		"EXIST(C>O AND V>0,5)":            true,
		"NOT (C>MA(C,20))":                false,
	} {
		result, err := evaluator.Evaluate(context.Background(), f.EvaluateRequest{Formula: expression, Universe: []string{"S"}, AsOfDate: bars[4].Timestamp, LookbackBars: 60, DataPort: port})
		if err != nil {
			t.Fatalf("%s: %v", expression, err)
		}
		if result.Result.Selection == nil || (len(result.Result.Selection.StockCodes) > 0) != want {
			t.Fatalf("%s result=%+v want selected=%v", expression, result.Result, want)
		}
	}
}

func TestBacktestReplayUsesHistoricalDailyFields(t *testing.T) {
	_, evaluator := buildFormulaStackWithDailyFields(true)
	data := replayDailyFields{InMemory: dataport.NewInMemory()}
	executor := strategy.NewFormulaExecutor(evaluator, data)
	asOf := time.Date(2025, 12, 10, 0, 0, 0, 0, time.UTC)
	req := domexec.Request{
		Formula:  "SUM(SUPER_LARGE_NET_INFLOW,2) > 4 AND DAILY_IS_ST = 0",
		Universe: []string{"S"}, AsOfDate: asOf, LookbackBars: 2,
		Bars: map[string][]dommarket.Bar{
			"S": {
				{TradeDate: asOf.AddDate(0, 0, -1), Close: 10},
				{TradeDate: asOf, Close: 11},
				{TradeDate: asOf.AddDate(0, 0, 1), Close: 12},
			},
		},
		RuntimeCache: map[string]any{},
	}
	result, err := executor.Execute(context.Background(), req)
	if err != nil || len(result.Signals) != 1 || result.Signals[0].StockCode != "S" {
		t.Fatalf("daily fields missing from replay: %+v, %v", result, err)
	}
	req.AsOfDate = asOf.AddDate(0, 0, -1)
	result, err = executor.Execute(context.Background(), req)
	if err != nil || len(result.Signals) != 0 {
		t.Fatalf("earlier replay must not have two dates of daily fields: %+v, %v", result, err)
	}
}

type replayDailyFields struct {
	*dataport.InMemory
}

func (p replayDailyFields) LoadDailyFieldBars(ctx context.Context, req domainEval.BarsRequest) (map[string][]series.Bar, error) {
	return p.LoadBars(ctx, req)
}

func (p replayDailyFields) LoadDailyFields(_ context.Context, asOf time.Time, _ []string, bars map[string][]series.Bar) error {
	for _, stockBars := range bars {
		for i, bar := range stockBars {
			if !bar.Timestamp.After(asOf) {
				stockBars[i].DailyFields = map[string]float64{"SUPER_LARGE_NET_INFLOW": 3, "DAILY_IS_ST": 0}
			}
		}
	}
	return nil
}
