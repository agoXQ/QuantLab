package tests

import (
	"context"
	"testing"
	"time"

	appFormula "github.com/agoXQ/QuantLab/app/formula/application/formula"
)

const morningStarFormula = `{早晨之星 底部反转}
{第一根：大阴线}
Y1:=REF(C,2)<REF(O,2) AND (REF(O,2)-REF(C,2))/REF(C,2)*100>=2.5;
{第二根：星线 小实体 十字类}
Y2:=ABS(REF(C,1)-REF(O,1))/REF(O,1)*100<=1.5;
{第三根：大阳线 吞没前阴线一半以上}
Y3:=C>O AND (C-O)/O*100>=2.5 AND C>REF(C,2)+(REF(O,2)-REF(C,2))/2;
{整体在下跌低位更有效}
下跌趋势:=MA(C,5)<MA(C,10) AND MA(C,10)<MA(C,20);
早晨之星: Y1 AND Y2 AND Y3 AND 下跌趋势;`

func TestMorningStarCompileAndEvaluate(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	compiled, err := newService().Compile(ctx, morningStarFormula)
	if err != nil || compiled == nil || !compiled.Valid {
		t.Fatalf("compile: result=%+v error=%v", compiled, err)
	}
	svc, port := newEvaluatorService(t)
	start := time.Date(2023, 9, 7, 0, 0, 0, 0, time.UTC)
	closes := make([]float64, 20)
	for i := range closes {
		closes[i] = 42 - float64(i)
	}
	bars := mkBars(start, closes)
	bars[17].Open, bars[17].Close = 25, 24
	bars[18].Open, bars[18].Close = 23, 23
	bars[19].Open, bars[19].Close = 23, 25
	port.SetBars("MATCH", bars)
	port.SetBars("FLAT", mkBars(start, []float64{10, 10, 10}))
	res, err := svc.Evaluate(ctx, appFormula.EvaluateRequest{
		Formula: morningStarFormula, Universe: []string{"MATCH", "FLAT"},
		AsOfDate: bars[19].Timestamp, LookbackBars: 60, DataPort: port,
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.Result.Selection == nil || len(res.Result.Selection.StockCodes) != 1 || res.Result.Selection.StockCodes[0] != "MATCH" {
		t.Fatalf("unexpected selection: %+v", res.Result)
	}
}
