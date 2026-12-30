package svc

import (
	"encoding/json"
	ind "github.com/agoXQ/QuantLab/app/formula/domain/indicators"
	"math"
	"strings"
	"testing"
	"time"

	job "github.com/agoXQ/QuantLab/app/backtest/domain/backtestjob"
	"github.com/agoXQ/QuantLab/app/backtest/domain/executor"
	"github.com/agoXQ/QuantLab/app/backtest/domain/marketdata"
	"github.com/agoXQ/QuantLab/app/backtest/infrastructure/strategy"
	"github.com/agoXQ/QuantLab/app/formula/infrastructure/dataport"
	"github.com/agoXQ/QuantLab/pkg/replaydata"
)

func TestFrozenFilter(t *testing.T) {
	_, svc := buildFormulaStackWithDailyFields(true)
	exec := strategy.NewFormulaExecutor(svc, dataport.NewInMemory())
	days := time.Date(2025, 1, 2, 0, 0, 0, 0, time.UTC)
	req := executor.Request{Universe: []string{"A", "B"}, DataVersion: "prices-1", FormulaProfile: "tdx_daily_v1", Formula: "FILTER(CLOSE>OPEN,3)", LookbackBars: 10, Bars: map[string][]marketdata.Bar{}}
	for _, code := range req.Universe {
		for i := 0; i < 5; i++ {
			req.Bars[code] = append(req.Bars[code], marketdata.Bar{Open: 10, Close: 11, High: 11, Low: 10, TradeDate: days.AddDate(0, 0, i), Volume: 100})
		}
	}
	ctx := replaydata.With(t.Context(), &replaydata.Snapshot{Version: req.DataVersion, HistoryStart: map[string]string{"A": "2025-01-02", "B": "2025-01-02"}})
	for _, start := range []int{0, 2} {
		ctx := replaydata.With(t.Context(), replaydata.Get(ctx))
		for i := start; i < 5; i++ {
			req.AsOfDate = days.AddDate(0, 0, i)
			out, err := exec.Execute(ctx, req)
			want := 0
			if i == 0 || i == 4 {
				want = 2
			}
			if err != nil || len(out.Signals) != want {
				t.Errorf("resume=%d offset=%d got %+v err %v", start, i, out, err)
			}
		}
		cache, _ := replaydata.Attempt(ctx)
		count := 0
		cache.Range(func(_, entry any) bool {
			count++
			if got := entry.(*ind.FilterCursor).Advanced; got != 5 {
				t.Errorf("advanced %d, want 5", got)
			}
			return true
		})
		if count != 2 {
			t.Errorf("expected two state partitions, got %d", count)
		}
	}
}
func TestFrozenIndex(t *testing.T) {
	_, svc := buildFormulaStackWithDailyFields(true)
	exec := strategy.NewFormulaExecutor(svc, dataport.NewInMemory())
	day := time.Date(2025, 1, 2, 0, 0, 0, 0, time.UTC)
	req := executor.Request{Universe: []string{"000300"}, DataVersion: "prices-1", FormulaProfile: "tdx_daily_v1", Formula: "CLOSE/REF(CLOSE,10)-INDEX_CLOSE('000300')/REF(INDEX_CLOSE('000300'),10)", LookbackBars: 20, Bars: map[string][]marketdata.Bar{}}
	index := map[string]float64{}
	for i := 0; i < 11; i++ {
		req.AsOfDate = day.AddDate(0, 0, i)
		index[req.AsOfDate.Format(time.DateOnly)] = 100 + float64(i)*0.4
		req.Bars["000300"] = append(req.Bars["000300"], marketdata.Bar{TradeDate: req.AsOfDate, Close: 100 + float64(i), Volume: 100})
	}
	ctx := replaydata.With(t.Context(), &replaydata.Snapshot{Version: req.DataVersion, References: map[string]map[string]float64{"index:000300.SH": index}})
	out, err := exec.Execute(ctx, req)
	if err != nil || len(out.Signals) != 1 || math.IsNaN(out.Signals[0].Score) || out.Signals[0].Score < .059999 || out.Signals[0].Score > .060001 {
		t.Fatalf("%+v %v", out, err)
	}
}

func TestReferencePlan(t *testing.T) {
	j := &job.BacktestJob{FormulaProfile: "tdx_daily_v1", Formula: "CLOSE/REF(CLOSE,10)-INDEX_CLOSE('000300')/REF(INDEX_CLOSE('000300'),10)"}
	report, reason := PrepareResearch(t.Context(), j, "none")
	b, _ := json.Marshal(report)
	if reason != "" || !report.Ready || len(report.Issues) != 0 || report.Bars != 11 || !strings.Contains(string(b), "index:000300.SH") {
		t.Errorf("plan %s: %s", reason, b)
	}
}
func TestNoFutureReference(t *testing.T) {
	_, svc := buildFormulaStackWithDailyFields(true)
	exec := strategy.NewFormulaExecutor(svc, dataport.NewInMemory())
	day := time.Date(2025, 1, 2, 0, 0, 0, 0, time.UTC)
	req := executor.Request{Universe: []string{"A"}, DataVersion: "p", FormulaProfile: "tdx_daily_v1", Formula: "INDEX_CLOSE('000300')>0", LookbackBars: 3, Bars: map[string][]marketdata.Bar{"A": {{TradeDate: day, Close: 11, Volume: 10}, {TradeDate: day.AddDate(0, 0, 1), Close: 12, Volume: 15}}}, AsOfDate: day.AddDate(0, 0, 1)}
	ref := map[string]float64{"2025-01-02": 101, "2025-01-03": 0, "2025-01-04": 103}
	ctx := replaydata.With(t.Context(), &replaydata.Snapshot{Version: "p", References: map[string]map[string]float64{"index:000300.SH": ref}})
	out, err := exec.Execute(ctx, req)
	if err != nil || len(out.Signals) != 0 {
		t.Errorf("no common day: %+v %v", out, err)
	}
	delete(ref, "2025-01-03")
	if _, err := exec.Execute(ctx, req); err == nil {
		t.Errorf("missing evidence accepted")
	}
}

func TestAdjustmentAnchor(t *testing.T) {
	_, svc := buildFormulaStackWithDailyFields(true)
	exec := strategy.NewFormulaExecutor(svc, dataport.NewInMemory())
	day := time.Date(2025, 1, 2, 0, 0, 0, 0, time.UTC)
	req := executor.Request{Universe: []string{"A"}, DataVersion: "p", FormulaProfile: "tdx_daily_v1", Formula: "REF(SECURITY('000300.SZ',CLOSE),1)", LookbackBars: 2, Bars: map[string][]marketdata.Bar{"A": {{TradeDate: day, Close: 101, Volume: 1}, {TradeDate: day.AddDate(0, 0, 1), Close: 100, Volume: 2}}}, AsOfDate: day.AddDate(0, 0, 1)}
	k := "equity:000300.SZ"
	for mode, want := range map[string]float64{"pre": 50, "post": 200, "none": 100} {
		ctx := replaydata.With(t.Context(), &replaydata.Snapshot{Version: "p", Adjustment: mode, References: map[string]map[string]float64{k: {"2025-01-02": 100, "2025-01-03": 50}}, Factors: map[string]map[string]float64{k: {"2025-01-02": 2, "2025-01-03": 4, "2025-01-04": 8}}})
		got, err := exec.Execute(ctx, req)
		if err != nil || len(got.Signals) != 1 || got.Signals[0].Score != want {
			t.Errorf("%s got %+v %v", mode, got, err)
		}
	}
}

func TestRunFilterSignals(t *testing.T) {
	_, svc := buildFormulaStackWithDailyFields(true)
	exec := strategy.NewFormulaExecutor(svc, dataport.NewInMemory())
	start := time.Date(2026, 1, 5, 0, 0, 0, 0, time.UTC)
	for formula, want := range map[string]string{
		"FILTER(C>O,2)": "1001001", "FILTER(C>O,1)": "1010101", "FILTER(C>O,0)": "1000000",
		"REF(FILTER(C>O,2),1)>0": "0100100", "FILTER(REF(C,1)>O,2)": "1001001",
		"FILTER(C>O,1) AND FILTER(C>O,2)": "1000001", "FILTER(C>O,2) AND RANK(C)>0": "1001001",
	} {
		req := executor.Request{Universe: []string{"A"}, DataVersion: "prices", FormulaProfile: "tdx_daily_v1", Formula: formula, LookbackBars: 3, Bars: map[string][]marketdata.Bar{}}
		run := replaydata.NewFilterRun("2026-01-05", "test")
		ctx := replaydata.WithFilters(t.Context(), run)
		got := ""
		for i := -1; i < 7; i++ {
			req.AsOfDate = start.AddDate(0, 0, i)
			req.Bars["A"] = append(req.Bars["A"], marketdata.Bar{TradeDate: req.AsOfDate, Open: 10, Close: 11, High: 11, Low: 10, Volume: 100})
			if i < 0 {
				continue
			}
			if i == 1 || i == 4 {
				b, err := json.Marshal(run)
				if err != nil {
					t.Fatal(err)
				}
				run = new(replaydata.FilterRun)
				if json.Unmarshal(b, run) != nil || run.Check("2026-01-05", "test") != nil {
					t.Fatal("checkpoint")
				}
				ctx = replaydata.WithFilters(t.Context(), run)
			}
			for repeat := 0; repeat < 2; repeat++ {
				out, err := exec.Execute(ctx, req)
				if err != nil {
					t.Fatal(formula, err)
				}
				if repeat == 1 {
					if len(out.Signals) > 0 {
						got += "1"
					} else {
						got += "0"
					}
				}
			}
		}
		if got != want {
			t.Errorf("%s got %s want %s", formula, got, want)
		}
	}
}

func TestFilterHaltAndResume(t *testing.T) {
	_, svc := buildFormulaStackWithDailyFields(true)
	ex := strategy.NewFormulaExecutor(svc, dataport.NewInMemory())
	day := time.Date(2026, 1, 13, 0, 0, 0, 0, time.UTC)
	run := replaydata.NewFilterRun("2026-01-13", "fixture")
	ctx := replaydata.WithFilters(t.Context(), run)
	req := executor.Request{Universe: []string{"688005"}, DataVersion: "fixture", FormulaProfile: "tdx_daily_v1", Formula: "REF(FILTER(C>0,1),1)>0", LookbackBars: 2, Bars: map[string][]marketdata.Bar{}}
	for _, i := range []int{0, 1, 2, 3, 6, 7} {
		req.AsOfDate = day.AddDate(0, 0, i)
		halted := i >= 1 && i <= 3
		vol := int64(1000)
		if halted {
			vol = 0
		}
		req.Bars["688005"] = append(req.Bars["688005"], marketdata.Bar{TradeDate: req.AsOfDate, Open: 37.35, High: 37.35, Low: 37.35, Close: 37.35, Volume: vol, Halted: halted})
		out, e := ex.Execute(ctx, req)
		if e != nil || (len(out.Signals) == 1) != (i == 6) {
			t.Errorf("day=%d signal=%v err=%v", i, out, e)
		}
	}
}
