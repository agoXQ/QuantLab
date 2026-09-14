package tests

import (
	"context"
	"fmt"
	"os"
	"reflect"
	"runtime"
	"sort"
	"testing"
	"time"

	appBacktest "github.com/agoXQ/QuantLab/app/backtest/application/backtest"
	"github.com/agoXQ/QuantLab/app/backtest/domain/backtestjob"
	domexplain "github.com/agoXQ/QuantLab/app/backtest/domain/explain"
	dommarket "github.com/agoXQ/QuantLab/app/backtest/domain/marketdata"
	"github.com/agoXQ/QuantLab/app/backtest/domain/valueobject"
	"github.com/agoXQ/QuantLab/app/backtest/infrastructure/repository/memory"
)

func TestFullMarketMorningStarMemory(t *testing.T) {
	if os.Getenv("QUANTLAB_MEMORY_TEST") != "1" {
		t.Skip("set QUANTLAB_MEMORY_TEST=1 for the full-market memory reproduction")
	}
	fx := newFixture(t)
	days := daily(time.Date(2023, 9, 7, 0, 0, 0, 0, time.UTC), 65)
	universe := make([]string, 5527)
	for i := range universe {
		universe[i] = fmt.Sprintf("%06d", i)
		fx.provider.SetBars(universe[i], linearBars(days, 10, 0.1))
	}
	fx.provider.SetCalendar(days)
	formula := `Y1:=REF(C,2)<REF(O,2) AND (REF(O,2)-REF(C,2))/REF(C,2)*100>=2.5;
Y2:=ABS(REF(C,1)-REF(O,1))/REF(O,1)*100<=1.5;
Y3:=C>O AND (C-O)/O*100>=2.5 AND C>REF(C,2)+(REF(O,2)-REF(C,2))/2;
DOWN:=MA(C,5)<MA(C,10) AND MA(C,10)<MA(C,20);
RESULT: Y1 AND Y2 AND Y3 AND DOWN;`
	job, err := fx.svc.Create(context.Background(), appBacktest.CreateBacktestRequest{
		UserID: 1, Formula: formula, Universe: universe, InitialCapital: 100000,
		Range:  valueobject.DateRange{Start: days[0], End: days[len(days)-1]},
		Config: backtestjob.Config{LookbackBars: 60, SellRule: "CLOSE < MA(CLOSE,20)"},
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	done := make(chan struct{})
	peak := make(chan uint64, 1)
	go func() {
		ticker := time.NewTicker(20 * time.Millisecond)
		defer ticker.Stop()
		var maxHeap uint64
		for {
			select {
			case <-ticker.C:
				var stats runtime.MemStats
				runtime.ReadMemStats(&stats)
				maxHeap = max(maxHeap, stats.HeapAlloc)
			case <-done:
				peak <- maxHeap
				return
			}
		}
	}()
	result, err := fx.svc.Run(ctx, job.Job.ID)
	close(done)
	t.Logf("sampled peak Go HeapAlloc: %.1f MiB", float64(<-peak)/(1<<20))
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Snapshots) != len(days) {
		t.Fatalf("expected %d days, got %d", len(days), len(result.Snapshots))
	}
}

func TestServiceWindowedReplayMatchesFullHistory(t *testing.T) {
	days := daily(time.Date(2024, 1, 2, 0, 0, 0, 0, time.UTC), 145)
	var baseline *appBacktest.RunResult
	var baselineLogs []domexplain.DailyLog
	for _, mode := range []string{"fallback", "windowed", "partial-calendar"} {
		t.Run(mode, func(t *testing.T) {
			fx := newFixture(t)
			for i, code := range []string{"000001", "000002"} {
				bars := linearBars(days, 10+float64(i), 0.1)
				for j := range bars {
					if (j/7+i)%2 == 0 {
						bars[j].Close = bars[j].Open - 0.5
					}
				}
				fx.provider.SetBars(code, bars)
			}
			// Suspensions span both window boundaries, so market-calendar
			// lookbacks cannot supply the required per-stock indicator history.
			sparse := linearBars(days, 12, 0.1)
			kept := make([]dommarket.Bar, 0, len(sparse))
			for i, bar := range sparse {
				if (i >= 45 && i < 75) || (i >= 105 && i < 135) {
					continue
				}
				kept = append(kept, bar)
			}
			fx.provider.SetBars("000003", kept)
			if mode == "windowed" {
				fx.provider.SetCalendar(days)
			} else if mode == "partial-calendar" {
				partial := append([]time.Time{}, days[5:35]...)
				partial = append(partial, days[40:130]...)
				fx.provider.SetCalendar(partial)
			}
			market := &recordingReplayProvider{Provider: fx.provider}
			explains := &recordingExplainRepository{Repository: memory.NewExplainRepository()}
			fx.deps.MarketData = market
			fx.deps.Explains = explains
			fx.svc = appBacktest.NewService(fx.deps)
			cfg := backtestjob.DefaultConfig()
			cfg.LookbackBars = 10
			cfg.MaxPositionCount = 3
			cfg.SellRule = "CLOSE < OPEN"
			cfg.RankingRule = "CLOSE"
			created, err := fx.svc.Create(context.Background(), appBacktest.CreateBacktestRequest{
				UserID: 1, Formula: "CLOSE > MA(CLOSE, 3)", Universe: []string{"000001", "000002", "000003"},
				InitialCapital: 100_000, Range: valueobject.DateRange{Start: days[0], End: days[len(days)-1]}, Config: cfg,
			})
			if err != nil {
				t.Fatal(err)
			}
			result, err := fx.svc.Run(context.Background(), created.Job.ID)
			if err != nil {
				t.Fatal(err)
			}
			logs, err := explains.ListByJob(context.Background(), created.Job.ID, 1000)
			if err != nil {
				t.Fatal(err)
			}
			if len(result.Snapshots) != len(days) || len(logs) != len(days) || len(result.Trades) == 0 {
				t.Fatalf("incomplete replay: snapshots=%d logs=%d trades=%d", len(result.Snapshots), len(logs), len(result.Trades))
			}
			// Portfolio snapshots enumerate a map; position order is not part
			// of replay semantics and can differ between equivalent runs.
			for _, snapshot := range result.Snapshots {
				sort.Slice(snapshot.Positions, func(i, j int) bool {
					return snapshot.Positions[i].StockCode < snapshot.Positions[j].StockCode
				})
			}
			for _, size := range explains.batchSizes {
				if size > 20 {
					t.Fatalf("unbounded explanation batch: %d", size)
				}
			}
			if mode == "windowed" {
				if len(market.requests) != 3 {
					t.Fatalf("expected 3 market windows, got %d", len(market.requests))
				}
				for i, req := range market.requests {
					if req.Range.End.Sub(req.Range.Start) > 59*24*time.Hour {
						t.Fatalf("market window exceeds 60 replay days: %+v", req.Range)
					}
					if i > 0 && !req.Range.Start.After(market.requests[i-1].Range.End) {
						t.Fatal("market request reloads retained history")
					}
				}
			}
			if baseline == nil {
				baseline, baselineLogs = result, logs
				return
			}
			if !reflect.DeepEqual(result.Report, baseline.Report) {
				t.Errorf("reports differ: got %+v want %+v", result.Report, baseline.Report)
			}
			for i := range result.Snapshots {
				if !reflect.DeepEqual(result.Snapshots[i], baseline.Snapshots[i]) {
					t.Fatalf("snapshot %d differs: got %+v want %+v", i, result.Snapshots[i], baseline.Snapshots[i])
				}
			}
			if !reflect.DeepEqual(result.Trades, baseline.Trades) || !reflect.DeepEqual(result.Orders, baseline.Orders) {
				t.Fatal("windowed replay differs from full-history trades or orders")
			}
			for i := range logs {
				if !reflect.DeepEqual(logs[i], baselineLogs[i]) {
					t.Fatalf("log %d differs: got %+v want %+v", i, logs[i], baselineLogs[i])
				}
			}
		})
	}
}

type recordingReplayProvider struct {
	dommarket.Provider
	requests []dommarket.BarsRequest
}

func (p *recordingReplayProvider) LoadBars(ctx context.Context, req dommarket.BarsRequest) (map[string][]dommarket.Bar, error) {
	p.requests = append(p.requests, req)
	return p.Provider.LoadBars(ctx, req)
}

type recordingExplainRepository struct {
	domexplain.Repository
	batchSizes []int
}

func (r *recordingExplainRepository) BulkInsert(ctx context.Context, logs []domexplain.DailyLog) error {
	r.batchSizes = append(r.batchSizes, len(logs))
	return r.Repository.BulkInsert(ctx, logs)
}
