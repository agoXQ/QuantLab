package svc

import (
	"context"
	"testing"
	"time"

	f "github.com/agoXQ/QuantLab/app/formula/application/formula"
	"github.com/agoXQ/QuantLab/app/formula/infrastructure/dataport"
)

func TestBacktestFormulaStackEnforcesPublicCapabilities(t *testing.T) {
	compiler, evaluator := buildFormulaStack()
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
