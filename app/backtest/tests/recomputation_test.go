package tests

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"reflect"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	app "github.com/agoXQ/QuantLab/app/backtest/application/backtest"
	"github.com/agoXQ/QuantLab/app/backtest/domain/backtestjob"
	ex "github.com/agoXQ/QuantLab/app/backtest/domain/executor"
	"github.com/agoXQ/QuantLab/app/backtest/domain/explain"
	"github.com/agoXQ/QuantLab/app/backtest/domain/valueobject"
	mem "github.com/agoXQ/QuantLab/app/backtest/infrastructure/repository/memory"
	"github.com/agoXQ/QuantLab/pkg/replaymetrics"
	"github.com/agoXQ/QuantLab/pkg/tradingplan"
)

type signalRow struct {
	Day, Rule string
	Signals   []ex.Signal
}

type runTrace struct {
	*app.RunResult
	Logs     []explain.DailyLog
	Rows     []signalRow
	Duration time.Duration
	Counters map[string]int64
}

type traceExecutor struct {
	ex.StrategyExecutor
	mu   sync.Mutex
	rows []signalRow
}

func (e *traceExecutor) Execute(ctx context.Context, q ex.Request) (*ex.Result, error) {
	start := time.Now()
	r, err := e.StrategyExecutor.Execute(ctx, q)
	replaymetrics.Add(ctx, "evaluate_ns", time.Since(start).Nanoseconds())
	if err == nil && r != nil {
		e.mu.Lock()
		e.rows = append(e.rows, signalRow{q.AsOfDate.Format(time.DateOnly), q.Formula, append([]ex.Signal(nil), r.Signals...)})
		e.mu.Unlock()
	}
	return r, err
}

func runRecomputation(t *testing.T, size int) *runTrace {
	t.Helper()
	return runRecomputationWith(t, size, nil)
}

func runRecomputationWith(t *testing.T, size int, modify func(*fixture)) *runTrace {
	t.Helper()
	return runRecomputationObserved(t, size, modify, nil)
}

// When requested, fingerprint the generated inputs before the Run timer.
func runRecomputationObserved(t *testing.T, size int, modify func(*fixture), input io.Writer) *runTrace {
	t.Helper()
	encode := func(x any) {
		t.Helper()
		if err := json.NewEncoder(input).Encode(x); err != nil {
			t.Fatal(err)
		}
	}
	fx := newFixture(t)
	if modify != nil {
		modify(fx)
	}
	obs := &traceExecutor{StrategyExecutor: fx.deps.Executor}
	fx.deps.Executor = obs
	fx.deps.Explains = mem.NewExplainRepository()
	svc := app.NewService(fx.deps)
	days := daily(time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC), 120)
	fx.provider.SetCalendar(days)
	codes := make([]string, size)
	for k := range codes {
		codes[k] = fmt.Sprintf("%06d", k+1)
		bars := linearBars(days, 10+float64(k%30), .01)
		for j := range bars {
			p := 15 + float64(k%20) + float64((k+j)%33)/10
			bars[j].Open = p
			bars[j].Close = p
			bars[j].High = p
			bars[j].Low = p
		}
		if input != nil {
			encode(bars)
		}
		fx.provider.SetBars(codes[k], bars)
	}
	plan := &tradingplan.Plan{
		Version: 2, EntryMode: "direct", PositionMode: "equal", ExitMode: "clear",
		MaxPositions: 10, BuySteps: []*tradingplan.Step{{Ratio: 1}},
	}
	req := app.CreateBacktestRequest{
		UserID: 1, Formula: "CLOSE>0", FormulaProfile: "tdx_daily_v1",
		Universe: codes, InitialCapital: 1e6,
		Range:  valueobject.DateRange{Start: days[0], End: days[len(days)-1]},
		Config: backtestjob.Config{TradingPlan: plan, SellRule: "MA(CLOSE,5)<MA(CLOSE,60)", LookbackBars: 60},
	}
	if input != nil {
		encode(req)
	}
	c, err := svc.Create(t.Context(), req)
	if err != nil {
		t.Fatal(err)
	}
	if input != nil {
		runtime.GC() // discard input serialization buffers before measuring Run
	}
	ctx, counter := replaymetrics.Observe(t.Context())
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	start := time.Now()
	res, err := svc.Run(ctx, c.Job.ID)
	elapsed := time.Since(start)
	runtime.ReadMemStats(&after)
	replaymetrics.Add(ctx, "allocated_bytes", int64(after.TotalAlloc-before.TotalAlloc))
	if err != nil {
		t.Fatal(err)
	}
	logs, err := svc.GetExplanations(t.Context(), c.Job.ID, 120)
	if err != nil || len(logs) != 120 || len(res.Snapshots) != 120 || len(res.Trades) == 0 {
		t.Fatalf("incomplete replay: %v", err)
	}
	return &runTrace{res, logs, obs.rows, elapsed, counter.Snapshot()}
}

func compareTrace(a, b *runTrace) error {
	// A lost exit can change which rules are evaluated on later days.
	// Report the earliest changed signal before considering the final count.
	for i, x := range a.Rows[:min(len(a.Rows), len(b.Rows))] {
		y := b.Rows[i]
		if x.Day != y.Day || x.Rule != y.Rule {
			return fmt.Errorf("evaluation %d: %s %s vs %s %s", i, x.Day, x.Rule, y.Day, y.Rule)
		}
		for k, item := range x.Signals {
			if k >= len(y.Signals) {
				return fmt.Errorf("%s %s signal[%d] expected %+v, missing", x.Day, x.Rule, k, item)
			}
			if item != y.Signals[k] {
				return fmt.Errorf("%s %s signal[%d] expected %+v, got %+v", x.Day, x.Rule, k, item, y.Signals[k])
			}
		}
		if len(x.Signals) < len(y.Signals) {
			return fmt.Errorf("%s unexpected signal %+v", x.Day, y.Signals[len(x.Signals)])
		}
	}
	if len(a.Rows) != len(b.Rows) {
		at := min(len(a.Rows), len(b.Rows))
		extra := a.Rows
		if len(b.Rows) > len(a.Rows) {
			extra = b.Rows
		}
		return fmt.Errorf("%s %s evaluation count %d vs %d", extra[at].Day, extra[at].Rule, len(a.Rows), len(b.Rows))
	}
	for _, v := range []struct {
		key  string
		a, b any
	}{
		{"orders", a.Orders, b.Orders}, {"trades", a.Trades, b.Trades}, {"snapshots", a.Snapshots, b.Snapshots}, {"explanations", a.Logs, b.Logs},
	} {
		x, y := reflect.ValueOf(v.a), reflect.ValueOf(v.b)
		n := min(x.Len(), y.Len())
		for i := 0; i < n; i++ {
			u, w := x.Index(i).Interface(), y.Index(i).Interface()
			if !reflect.DeepEqual(u, w) {
				return fmt.Errorf("%s[%d] %+v vs %+v", v.key, i, u, w)
			}
		}
		if x.Len() != y.Len() {
			extra := x
			if y.Len() > x.Len() {
				extra = y
			}
			return fmt.Errorf("%s count %d vs %d, first unmatched [%d] %+v", v.key, x.Len(), y.Len(), n, extra.Index(n).Interface())
		}
	}
	if !reflect.DeepEqual(a.Report, b.Report) {
		return fmt.Errorf("report mismatch")
	}
	if a.Job.Config.ComparisonProof != b.Job.Config.ComparisonProof || a.Job.Config.CoverageDigest != b.Job.Config.CoverageDigest {
		return fmt.Errorf("input proofs differ")
	}
	return nil
}

func TestRecomputationTrace(t *testing.T) {
	a, b := runRecomputation(t, 32), runRecomputation(t, 32)
	if err := compareTrace(a, b); err != nil {
		t.Fatal(err)
	}
	b.Trades[0].OrderID++
	if compareTrace(a, b) == nil {
		t.Fatal("broken trade link accepted")
	}
	b.Trades[0].OrderID--
	for i, row := range b.Rows {
		if !strings.Contains(row.Rule, "MA(") || len(row.Signals) < 2 {
			continue
		}
		x := row.Signals[0].StockCode
		b.Rows[i].Signals = row.Signals[1:]
		if err := compareTrace(a, b); err == nil || !strings.Contains(err.Error(), x) || !strings.Contains(err.Error(), row.Day) {
			t.Fatalf("lost exit %s %s not identified: %v", row.Day, x, err)
		}
		b.Rows[i] = row
		row.Signals[0], row.Signals[1] = row.Signals[1], row.Signals[0]
		if compareTrace(a, b) == nil {
			t.Fatal("swapped signals accepted")
		}
		row.Signals[0], row.Signals[1] = row.Signals[1], row.Signals[0]
		b.Snapshots[8].TotalAsset = math.Nextafter(b.Snapshots[8].TotalAsset, math.Inf(1))
		if compareTrace(a, b) == nil {
			t.Fatal("one ULP NAV difference accepted")
		}
		return
	}
	t.Fatal("missing exit fixture")
}

func TestRecomputationEvaluationTiming(t *testing.T) {
	r := runRecomputation(t, 32)
	if n := r.Counters["evaluate_ns"]; n <= 0 || n > r.Duration.Nanoseconds() {
		t.Fatalf("invalid strategy duration %d ns in %s replay", n, r.Duration)
	}
}
