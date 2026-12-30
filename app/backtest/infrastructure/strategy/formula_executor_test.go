package strategy

import (
	"context"
	"testing"
	"time"

	domexec "github.com/agoXQ/QuantLab/app/backtest/domain/executor"
	dommarket "github.com/agoXQ/QuantLab/app/backtest/domain/marketdata"
	appFormula "github.com/agoXQ/QuantLab/app/formula/application/formula"
	domainCompiler "github.com/agoXQ/QuantLab/app/formula/domain/compiler"
	domainEval "github.com/agoXQ/QuantLab/app/formula/domain/evaluator"
	"github.com/agoXQ/QuantLab/app/formula/domain/series"
)

func TestFormulaExecutor_ReusesReplayBarsWithinRuntimeCache(t *testing.T) {
	asOf := time.Date(2026, 1, 5, 0, 0, 0, 0, time.UTC)
	var first map[string][]series.Bar
	svc := fakeEvaluatorService{probe: func(ctx context.Context, req appFormula.EvaluateRequest) error {
		out, err := req.DataPort.LoadBars(ctx, domainEval.BarsRequest{
			StockCodes:   []string{"000001.SZ"},
			AsOfDate:     asOf,
			LookbackBars: 1,
			Timeframe:    "day",
		})
		if err != nil {
			return err
		}
		if first == nil {
			first = out
			return nil
		}
		if len(first["000001.SZ"]) == 0 || len(out["000001.SZ"]) == 0 {
			t.Fatalf("expected cached bars, got first=%v out=%v", first, out)
		}
		if &first["000001.SZ"][0] != &out["000001.SZ"][0] {
			t.Fatal("expected second execution to reuse cached replay series")
		}
		return nil
	}}
	executor := NewFormulaExecutor(svc, &countingDataPort{})
	runtimeCache := map[string]any{}

	req := domexec.Request{
		Formula:      "CLOSE > MA(CLOSE, 20)",
		Universe:     []string{"000001.SZ"},
		AsOfDate:     asOf,
		LookbackBars: 1,
		Bars: map[string][]dommarket.Bar{
			"000001.SZ": {
				{TradeDate: asOf.AddDate(0, 0, -1), Open: 9, High: 11, Low: 8, Close: 10, Volume: 100},
				{TradeDate: asOf, Open: 10, High: 12, Low: 9, Close: 11, Volume: 120},
			},
		},
		RuntimeCache: runtimeCache,
	}
	if _, err := executor.Execute(context.Background(), req); err != nil {
		t.Fatalf("first Execute failed: %v", err)
	}
	if _, err := executor.Execute(context.Background(), req); err != nil {
		t.Fatalf("second Execute failed: %v", err)
	}
}

func TestFormulaExecutor_CachesFallbackBarsAndFinancials(t *testing.T) {
	asOf := time.Date(2026, 1, 5, 15, 0, 0, 0, time.UTC)
	port := &countingDataPort{}
	svc := fakeEvaluatorService{probe: func(ctx context.Context, req appFormula.EvaluateRequest) error {
		if _, err := req.DataPort.LoadBars(ctx, domainEval.BarsRequest{
			StockCodes:   []string{"000001.SZ", "000002.SZ"},
			AsOfDate:     asOf,
			LookbackBars: 20,
			DataVersion:  "v1",
			Timeframe:    "5m",
		}); err != nil {
			return err
		}
		if _, err := req.DataPort.LoadFinancialsLatest(ctx, domainEval.FinancialsRequest{
			StockCodes:  []string{"000002.SZ", "000001.SZ"},
			Metrics:     []string{"ROE", "PE"},
			AsOfDate:    asOf,
			DataVersion: "v1",
		}); err != nil {
			return err
		}
		return nil
	}}
	executor := NewFormulaExecutor(svc, port)
	runtimeCache := map[string]any{}
	req := domexec.Request{
		Formula:      `ANY_TF("5m", CLOSE > OPEN) AND ROE > 10`,
		Universe:     []string{"000001.SZ", "000002.SZ"},
		AsOfDate:     asOf,
		LookbackBars: 20,
		DataVersion:  "v1",
		Bars: map[string][]dommarket.Bar{
			"000001.SZ": {{TradeDate: asOf, Open: 10, High: 12, Low: 9, Close: 11}},
			"000002.SZ": {{TradeDate: asOf, Open: 20, High: 21, Low: 19, Close: 19.5}},
		},
		RuntimeCache: runtimeCache,
	}
	if _, err := executor.Execute(context.Background(), req); err != nil {
		t.Fatalf("first Execute failed: %v", err)
	}
	if _, err := executor.Execute(context.Background(), req); err != nil {
		t.Fatalf("second Execute failed: %v", err)
	}
	if port.barCalls != 1 {
		t.Fatalf("expected one fallback bar load, got %d", port.barCalls)
	}
	if port.financialCalls != 1 {
		t.Fatalf("expected one fallback financial load, got %d", port.financialCalls)
	}
}

type fakeEvaluatorService struct {
	probe func(context.Context, appFormula.EvaluateRequest) error
}

func (s fakeEvaluatorService) Evaluate(ctx context.Context, req appFormula.EvaluateRequest) (*appFormula.EvaluateResult, error) {
	if s.probe != nil {
		if err := s.probe(ctx, req); err != nil {
			return nil, err
		}
	}
	return &appFormula.EvaluateResult{
		FormulaHash: "test",
		Result: &domainEval.Result{
			PlanType:  domainCompiler.PlanTypeFilter,
			Selection: &domainEval.Selection{},
		},
	}, nil
}

type countingDataPort struct {
	barCalls       int
	financialCalls int
}

func (p *countingDataPort) LoadBars(_ context.Context, req domainEval.BarsRequest) (map[string][]series.Bar, error) {
	p.barCalls++
	out := make(map[string][]series.Bar, len(req.StockCodes))
	for _, code := range req.StockCodes {
		out[code] = []series.Bar{{Timestamp: req.AsOfDate, Open: 1, High: 2, Low: 1, Close: 2}}
	}
	return out, nil
}

func (p *countingDataPort) LoadFinancialsLatest(_ context.Context, req domainEval.FinancialsRequest) (map[string]map[string]float64, error) {
	p.financialCalls++
	out := make(map[string]map[string]float64, len(req.StockCodes))
	for _, code := range req.StockCodes {
		out[code] = map[string]float64{"PE": 10, "ROE": 12}
	}
	return out, nil
}

func TestPhaseOneArchivedNoFallback(t *testing.T) {
	p := replayDataPort{archived: true, fallback: &countingDataPort{}}
	if _, err := p.LoadBars(t.Context(), domainEval.BarsRequest{Timeframe: "5m"}); err == nil {
		t.Fatal("archived job accepted live timeframe")
	}
}
