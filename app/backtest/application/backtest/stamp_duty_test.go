package backtest

import (
	"testing"
	"time"

	"github.com/agoXQ/QuantLab/app/backtest/domain/backtestjob"
	"github.com/agoXQ/QuantLab/app/backtest/domain/matching"
	"github.com/agoXQ/QuantLab/app/backtest/domain/order"
	"github.com/agoXQ/QuantLab/app/backtest/domain/valueobject"
	engine "github.com/agoXQ/QuantLab/app/backtest/infrastructure/matching"
)

func TestExecutionDateDuty(t *testing.T) {
	cfg := backtestjob.Config{StampDutyMode: "historical", StampDutyVersion: backtestjob.HistoricalStampDutyVersion, CommissionRate: 0.0003, SlippageRate: 0.001, MinCommission: 5}
	for date, want := range map[string]float64{"2019-12-31": -1, "2020-01-01": 0.001, "2023-08-25": 0.001, "2023-08-28": 0.0005, "2026-12-16": 0.0005, "2026-12-17": -1} {
		d, _ := time.Parse(time.DateOnly, date)
		costs, err := matchingCosts(cfg, d)
		if want < 0 {
			if err == nil {
				t.Fatalf("extrapolation %s", date)
			}
			continue
		}
		if err != nil || costs.StampDutyRate != want || costs.CommissionRate != cfg.CommissionRate || costs.SlippageRate != cfg.SlippageRate || costs.MinCommission != cfg.MinCommission {
			t.Fatalf("%s %+v %v", date, costs, err)
		}
	}
	for _, mode := range []string{"", "fixed"} {
		cfg := backtestjob.Config{StampDutyMode: mode, StampDutyRate: 0.002}
		costs, err := matchingCosts(cfg, time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC))
		if err != nil || costs.StampDutyRate != 0.002 {
			t.Fatal(mode, costs, err)
		}
	}
}

func TestHistoricalSellOnlyDuty(t *testing.T) {
	cfg := backtestjob.Config{StampDutyMode: "historical", StampDutyVersion: backtestjob.HistoricalStampDutyVersion}
	matcher := engine.NewNextOpenEngine(engine.EngineConfig{})
	for date, want := range map[string]float64{"2023-08-25": 10, "2023-08-28": 5} {
		day, _ := time.Parse(time.DateOnly, date)
		costs, err := matchingCosts(cfg, day)
		if err != nil {
			t.Fatal(err)
		}
		orders := []*order.Order{{StockCode: "000001", Quantity: 1000, Side: valueobject.OrderSideBuy}, {StockCode: "000001", Quantity: 1000, Side: valueobject.OrderSideSell}}
		fills, rejects := matcher.Match(orders, map[string]matching.BarSnapshot{"000001": {Open: 10, FillTime: day}}, costs)
		if len(rejects) != 0 || len(fills) != 2 || fills[0].StampDuty != 0 || fills[1].StampDuty != want {
			t.Fatalf("duty on %s: expected [0, %.2f]", date, want)
		}
	}
}
