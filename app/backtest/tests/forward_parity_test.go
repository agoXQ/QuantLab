package tests

import (
	"encoding/json"
	"math"
	"testing"
	"time"

	app "github.com/agoXQ/QuantLab/app/backtest/application/backtest"
	job "github.com/agoXQ/QuantLab/app/backtest/domain/backtestjob"
	md "github.com/agoXQ/QuantLab/app/backtest/domain/marketdata"
	"github.com/agoXQ/QuantLab/app/backtest/domain/matching"
	"github.com/agoXQ/QuantLab/app/backtest/domain/portfolio"
	vo "github.com/agoXQ/QuantLab/app/backtest/domain/valueobject"
)

// Compare an uninterrupted historical run with a serialized account restarted every close.
func TestForwardReplayParity(t *testing.T) {
	fx := newFixture(t)
	dates := daily(time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC), 8)
	fx.provider.SetCalendar(dates)
	codes := []string{"000001", "000002"}
	all := map[string][]md.Bar{}
	for i, c := range codes {
		all[c] = linearBars(dates, 100+float64(i), 1)
		fx.provider.SetBars(c, all[c])
	}
	cfg := job.Config{MaxPositionCount: 1, DecisionPolicy: &job.DecisionPolicy{Version: 1, MaxPositions: 1}, RankingRule: "CLOSE", BuyRule: "CLOSE>0", SellRule: "HOLD_DAYS>=3"}
	created, err := fx.svc.Create(ctxBg(), app.CreateBacktestRequest{FormulaProfile: "tdx_daily_v1", UserID: 1, Formula: "CLOSE>0", Universe: codes, InitialCapital: 100001, Range: vo.DateRange{Start: dates[0], End: dates[len(dates)-1]}, Config: cfg})
	if err != nil {
		t.Fatal(err)
	}
	j := created.Job
	run, err := fx.svc.Run(ctxBg(), j.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(run.Trades) < 2 || len(run.Snapshots) != len(dates) {
		t.Fatalf("incomplete replay %d trades %d closes", len(run.Trades), len(run.Snapshots))
	}
	state := app.ForwardState{Port: portfolio.New(j.ID, j.InitialCapital)}
	n := 0
	for i, d := range dates {
		bars := map[string][]md.Bar{}
		open := map[string]matching.BarSnapshot{}
		for _, c := range codes {
			bars[c] = all[c][:i+1]
			open[c] = matching.BarSnapshot{Open: all[c][i].Open, FillTime: d}
		}
		if len(state.Pending) > 0 {
			fills, err := state.Open(j, d, open, fx.deps.Matching)
			if err != nil {
				t.Fatal(err)
			}
			for _, got := range fills {
				if n >= len(run.Trades) {
					t.Fatal("extra fill")
				}
				want := run.Trades[n]
				n++
				if got.StockCode != want.StockCode || got.Side != want.Side || got.Quantity != want.Quantity || got.Price != want.Price || got.TradeTime.Day() != want.TradeTime.Day() {
					t.Fatalf("day %d fill %+v != %+v", i, got, want)
				}
			}
		}
		if err := state.Close(t.Context(), j, d, bars, fx.executor); err != nil {
			t.Fatal(err)
		}
		if got, want := state.Port.Snapshot(d).TotalAsset, run.Snapshots[i].TotalAsset; math.Abs(got-want) > .005 {
			t.Fatalf("day %d: equity %v != %v", i, got, want)
		}
		saved, err := json.Marshal(state)
		if err != nil {
			t.Fatal(err)
		}
		state = app.ForwardState{}
		if err = json.Unmarshal(saved, &state); err != nil {
			t.Fatal(err)
		}
	}
	if n != len(run.Trades) {
		t.Fatalf("%d fills, replay has %d", n, len(run.Trades))
	}
}
