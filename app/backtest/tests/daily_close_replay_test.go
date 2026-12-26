package tests

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	app "github.com/agoXQ/QuantLab/app/backtest/application/backtest"
	"github.com/agoXQ/QuantLab/app/backtest/domain/backtestjob"
	ex "github.com/agoXQ/QuantLab/app/backtest/domain/executor"
	"github.com/agoXQ/QuantLab/app/backtest/domain/valueobject"
	mem "github.com/agoXQ/QuantLab/app/backtest/infrastructure/repository/memory"
	domainInd "github.com/agoXQ/QuantLab/app/formula/domain/indicators"
	"github.com/agoXQ/QuantLab/app/formula/domain/trading"
	"github.com/agoXQ/QuantLab/app/formula/infrastructure/indicators"
	"github.com/agoXQ/QuantLab/pkg/replaymetrics"
	"github.com/agoXQ/QuantLab/pkg/tradingplan"
)

// Deliberately wrong for V2. Unheld securities with exit signals must also be
// excluded from the candidates eligible for new entries and rotations.
type heldExitsOnly struct{ ex.StrategyExecutor }

func (h heldExitsOnly) Execute(ctx context.Context, req ex.Request) (*ex.Result, error) {
	if strings.HasPrefix(req.Formula, "MA(") {
		var held []string
		for _, code := range req.Universe {
			if trading.From(ctx).Value(code, "POSITION_QTY") > 0 {
				held = append(held, code)
			}
		}
		req.Universe = held
	}
	return h.StrategyExecutor.Execute(ctx, req)
}

// Limit the same built-in library to its original full-series interface.
// This keeps parsing, resolved windows, execution, and logging identical.
type fullSeriesOnly struct{ domainInd.Library }

func useFullSeries(fx *fixture) {
	fx.deps.Executor = fixtureExecutor(fx.formula, fullSeriesOnly{indicators.NewLibrary()})
}

func TestDailyCloseV2Trading(t *testing.T) {
	size := 32
	if os.Getenv("QUANTLAB_MA_FULL") == "1" {
		size = 3000
	}
	baseline := runRecomputationWith(t, size, useFullSeries)
	candidate := runRecomputation(t, size)
	if err := compareTrace(baseline, candidate); err != nil {
		t.Fatal(err)
	}
	clipped := runRecomputationWith(t, size, func(fx *fixture) { fx.deps.Executor = heldExitsOnly{fx.executor} })
	err := compareTrace(baseline, clipped)
	if err == nil || !strings.Contains(err.Error(), "signal") || len(baseline.Trades) == len(clipped.Trades) {
		t.Fatalf("held-only mutation undetected: %v, trades %d vs %d", err, len(baseline.Trades), len(clipped.Trades))
	}
	t.Logf("size=%d trades=%d held_only_trades=%d first_diff=%v full_series=%s %v last_point=%s %v", size, len(candidate.Trades), len(clipped.Trades), err, baseline.Duration, baseline.Counters, candidate.Duration, candidate.Counters)
	if baseline.Counters["fast_evals"] != 0 || candidate.Counters["fast_evals"] == 0 || candidate.Counters["converted_bars"] != 0 || candidate.Counters["ma_points"] >= baseline.Counters["ma_points"] {
		t.Fatal("did not compare the full-series execution to the daily shortcut")
	}
}

func replayRotation(t *testing.T, setup func(*fixture)) *runTrace {
	t.Helper()
	fx := newFixture(t)
	if setup != nil {
		setup(fx)
	}
	obs := &traceExecutor{StrategyExecutor: fx.deps.Executor}
	fx.deps.Executor = obs
	fx.deps.Explains = mem.NewExplainRepository()
	svc := app.NewService(fx.deps)
	days := daily(time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC), 6)
	fx.provider.SetCalendar(days)
	codes := strings.Split("ABCDEFGHIJKL", "")
	for _, code := range codes {
		slope := 0.
		if code == "A" || code == "K" {
			slope = -.5
		}
		fx.provider.SetBars(code, linearBars(days, 10, slope))
	}
	plan := &tradingplan.Plan{Version: 2, EntryMode: "direct", PositionMode: "equal", ExitMode: "clear", MaxPositions: 10, Rebalance: "rotate", Period: "daily", BuySteps: []*tradingplan.Step{{Ratio: 1}}}
	created, err := svc.Create(t.Context(), app.CreateBacktestRequest{UserID: 1, Formula: "CLOSE>0", FormulaProfile: "tdx_daily_v1", Universe: codes, InitialCapital: 1e6, Range: valueobject.DateRange{Start: days[0], End: days[len(days)-1]}, Config: backtestjob.Config{TradingPlan: plan, SellRule: "MA(C,1)<MA(C,2)", LookbackBars: 2}})
	if err != nil {
		t.Fatal(err)
	}
	ctx, counter := replaymetrics.Observe(t.Context())
	res, err := svc.Run(ctx, created.Job.ID)
	if err != nil {
		t.Fatal(err)
	}
	logs, err := svc.GetExplanations(ctx, created.Job.ID, len(days))
	if err != nil || len(logs) != len(days) {
		t.Fatalf("logs %v %v", len(logs), err)
	}
	return &runTrace{RunResult: res, Logs: logs, Rows: obs.rows, Counters: counter.Snapshot()}
}

func TestDailyCloseV2Rotate(t *testing.T) {
	baseline := replayRotation(t, useFullSeries)
	candidate := replayRotation(t, nil)
	if err := compareTrace(baseline, candidate); err != nil {
		t.Fatal(err)
	}
	if len(candidate.Snapshots[0].Positions) != 0 || len(candidate.Snapshots[1].Positions) != 10 {
		t.Fatal("expected empty and full portfolio")
	}
	var rotated bool
	for _, trade := range candidate.Trades {
		if trade.StockCode == "K" {
			t.Fatal("exit candidate K became eligible for entry")
		}
		if trade.StockCode == "L" {
			rotated = true
		}
	}
	if !rotated {
		t.Fatalf("no replacement chosen: %+v", candidate.Trades)
	}
}
