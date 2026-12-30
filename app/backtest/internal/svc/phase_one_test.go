package svc

import (
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	job "github.com/agoXQ/QuantLab/app/backtest/domain/backtestjob"
	exec "github.com/agoXQ/QuantLab/app/backtest/domain/executor"
	market "github.com/agoXQ/QuantLab/app/backtest/domain/marketdata"
	"github.com/agoXQ/QuantLab/app/backtest/infrastructure/strategy"
	"github.com/agoXQ/QuantLab/app/formula/infrastructure/dataport"
)

func TestPhaseOneReplay(t *testing.T) {
	_, ev := buildFormulaStackWithDailyFields(true)
	adapter := strategy.NewFormulaExecutor(ev, dataport.NewInMemory())
	start := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
	raw, err := os.ReadFile("../../testdata/phase_one.txt")
	if err != nil {
		t.Fatal(err)
	}
	dailyCases := string(raw)
	seen := map[string]bool{}
	for _, line := range strings.Split(strings.TrimSpace(dailyCases), "\n") {
		name, expr, _ := strings.Cut(line, " ")
		if seen[name] || !strings.Contains(expr, name+"(") {
			t.Fatal(name)
		}
		seen[name] = true
		t.Run(name, func(t *testing.T) {
			j := &job.BacktestJob{FormulaProfile: "tdx_daily_v1", Formula: expr}
			j.Range.Start = start.AddDate(0, 0, 4)
			j.Range.End = j.Range.Start
			r, why := PrepareResearch(t.Context(), j, "none")
			if why != "" {
				t.Fatalf("%s %+v", why, r.Issues)
			}
			var bars []market.Bar
			for i := 1; i <= 6; i++ {
				v := float64(i)
				bars = append(bars, market.Bar{TradeDate: start.AddDate(0, 0, i-1), Open: v - 1, Close: v, High: v + 1, Low: v - 1, Volume: 100, Amount: v * 100})
			}
			for _, future := range []float64{6, 900} {
				bars[5].Close = future
				req := exec.Request{Archived: true, FormulaProfile: j.FormulaProfile, Formula: expr, Universe: []string{"000001"}, AsOfDate: j.Range.End, LookbackBars: j.Config.LookbackBars, Bars: map[string][]market.Bar{"000001": bars}}
				got, e := adapter.Execute(t.Context(), req)
				if e != nil || len(got.Signals) != 1 || got.Signals[0].StockCode != "000001" || got.Signals[0].Score <= 0 {
					t.Fatalf("%s lookback=%d got=%+v error=%v", expr, req.LookbackBars, got, e)
				}
			}
		})
	}
	if len(seen) != 92 {
		t.Fatal(len(seen))
	}
}

func TestPhaseOneBoundaries(t *testing.T) {
	_, ev := buildFormulaStackWithDailyFields(true)
	adapter := strategy.NewFormulaExecutor(ev, dataport.NewInMemory())
	start := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
	var bars []market.Bar
	for i := 1; i <= 21; i++ {
		v := float64(i)
		bars = append(bars, market.Bar{TradeDate: start.AddDate(0, 0, i-1), Open: v - 1, Close: v, High: v + 1, Low: v - 1, Volume: 100, Amount: v * 100})
	}
	req := exec.Request{Archived: true, FormulaProfile: "tdx_daily_v1", Formula: "REF(MA(C,20),1)=10.5", Universe: []string{"000001"}, LookbackBars: 21, Bars: map[string][]market.Bar{"000001": bars}}
	for _, n := range []int{19, 20, 21} {
		req.AsOfDate = bars[n-1].TradeDate
		got, err := adapter.Execute(t.Context(), req)
		if err != nil || (len(got.Signals) > 0) != (n == 21) {
			t.Fatalf("day %d: %+v %v", n, got, err)
		}
	}
	req.Universe = append(req.Universe, "000002")
	req.Bars["000002"] = append([]market.Bar(nil), bars...)
	req.Bars["000002"][20].Open = 24
	req.Formula = "TESTSKIP(C<O);IFC(C>O,C,O)>0"
	got, err := adapter.Execute(t.Context(), req)
	if err != nil || len(got.Signals) != 1 || got.Signals[0].StockCode != "000001" {
		t.Fatalf("isolation: %+v %v", got, err)
	}
	req.Formula = "RANK(C)=1 AND PERCENT_RANK(C)=1 AND UNIVERSE_AVG(C)=21"
	got, err = adapter.Execute(t.Context(), req)
	if err != nil || len(got.Signals) != 2 {
		t.Fatalf("tied ranks: %+v %v", got, err)
	}
	req.Bars["000002"][20].Volume = 0
	got, err = adapter.Execute(t.Context(), req)
	if err != nil || len(got.Signals) != 1 {
		t.Fatalf("inactive: %+v %v", got, err)
	}
	req.Bars["000001"][20].Volume = 0
	got, err = adapter.Execute(t.Context(), req)
	if err != nil || len(got.Signals) != 0 {
		t.Fatalf("empty: %+v %v", got, err)
	}
}

// Exercise the replay adapter with read-only synthetic histories. This
// measures evaluation, not SQL coverage checks or snapshot compression.
func BenchmarkPhaseOneReplay(b *testing.B) {
	for _, stocks := range []int{1, 100, 5851} {
		for _, days := range []int{250, 500} {
			b.Run(fmt.Sprintf("stocks%d/days%d", stocks, days), func(b *testing.B) {
				_, ev := buildFormulaStackWithDailyFields(true)
				adapter := strategy.NewFormulaExecutor(ev, dataport.NewInMemory())
				start := time.Date(2021, 1, 1, 0, 0, 0, 0, time.UTC)
				bars := make([]market.Bar, days+20)
				for i := range bars {
					bars[i] = market.Bar{TradeDate: start.AddDate(0, 0, i), Close: float64(i + 1), Volume: 100}
				}
				req := exec.Request{Archived: true, FormulaProfile: "tdx_daily_v1", Formula: "ROUND2(WMA(C,20),2)>0", LookbackBars: 20, Bars: map[string][]market.Bar{}}
				for i := 1; i <= stocks; i++ {
					code := fmt.Sprintf("%06d", i)
					req.Universe = append(req.Universe, code)
					req.Bars[code] = bars
				}
				b.ResetTimer()
				for range b.N {
					for day := 20; day < len(bars); day++ {
						req.AsOfDate = bars[day].TradeDate
						got, err := adapter.Execute(b.Context(), req)
						if err != nil || len(got.Signals) != stocks {
							b.Fatalf("day=%d %v", day, err)
						}
					}
				}
			})
		}
	}
}
