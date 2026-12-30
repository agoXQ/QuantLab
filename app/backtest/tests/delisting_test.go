package tests

import (
	"context"
	app "github.com/agoXQ/QuantLab/app/backtest/application/backtest"
	j "github.com/agoXQ/QuantLab/app/backtest/domain/backtestjob"
	vo "github.com/agoXQ/QuantLab/app/backtest/domain/valueobject"
	"github.com/agoXQ/QuantLab/pkg/replaydata"
	"testing"
	"time"
)

func TestDelistingModes(t *testing.T) {
	for _, tc := range []struct {
		name     string
		research bool
		sell     string
		held     bool
	}{
		{"strict", false, "", true},
		{"strictSell", false, "C>10.05", true},
		{"research", true, "", true},
		{"researchSell", true, "C>10.05", true},
		{"empty", false, "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fx := newFixture(t)
			fx.deps.PinDelistings = func(_ context.Context, job *j.BacktestJob) error {
				job.Config.Sessions = &replaydata.Sessions{Delisting: map[string]string{"000001": "2024-01-04"}}
				return nil
			}
			fx.svc = app.NewService(fx.deps)
			dates := daily(time.Date(2024, 1, 2, 0, 0, 0, 0, time.UTC), 5)
			fx.provider.SetCalendar(dates)
			for _, code := range []string{"000001", "000002"} {
				bars := linearBars(dates, 10, 0.1)
				if code == "000001" {
					bars = bars[:2]
				} else {
					bars = linearBars(dates, 20, 0.1)
				}
				fx.provider.SetBars(code, bars)
				fx.formula.SetBars(code, formulaBars(bars))
			}
			formula := "C<15"
			if !tc.held {
				formula = "C<0"
			}
			created, err := fx.svc.Create(t.Context(), app.CreateBacktestRequest{UserID: 1, Formula: formula, Universe: []string{"000001", "000002"}, InitialCapital: 100000, Range: vo.DateRange{Start: dates[0], End: dates[4]}, Config: j.Config{ExecutionMode: vo.ExecutionModeTrading, MaxPositionCount: 1, LookbackBars: 5, SellRule: tc.sell}})
			if err != nil {
				t.Fatal(err)
			}
			job := created.Job
			if job.Config.Sessions == nil {
				t.Fatal("direct creation lost security boundaries")
			}
			if tc.research {
				job.Config.Sample = &j.SampleSelection{RequestedCount: 2}
			}
			if err = fx.deps.Jobs.Update(t.Context(), job); err != nil {
				t.Fatal(err)
			}
			r, err := fx.svc.Run(t.Context(), job.ID)
			if tc.held && !tc.research {
				saved, e := fx.deps.Jobs.Get(t.Context(), job.ID)
				if err == nil || e != nil || saved.ErrorMessage != "DELISTED_HOLDING" || saved.Status != "FAILED" || r != nil {
					t.Fatalf("expected safe stop: %v %v %s %s", err, e, saved.Status, saved.ErrorMessage)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if len(r.Snapshots) != 5 || r.Report == nil {
				t.Fatal("incomplete")
			}
			if tc.held {
				if len(r.Trades) != 1 || r.Snapshots[2].Cash != r.Snapshots[1].Cash || r.Snapshots[2].TotalAsset != r.Snapshots[2].Cash {
					t.Fatal("invalid zero recovery", len(r.Trades), r.Snapshots[2].TotalAsset, r.Snapshots[2].Cash)
				}
			} else if len(r.Trades) != 0 {
				t.Fatal("unexpected fills")
			}
		})
	}
}
