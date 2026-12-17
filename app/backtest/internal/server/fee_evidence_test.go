package server

import (
	job "github.com/agoXQ/QuantLab/app/backtest/domain/backtestjob"
	"github.com/agoXQ/QuantLab/app/backtest/domain/report"
	"slices"
	"testing"
)

func TestFeeEvidence(t *testing.T) {
	old := &evidence{j: &job.BacktestJob{Config: job.DefaultConfig()}, report: &report.PerformanceReport{}, complete: true, engine: engine}
	if c := old.summary()["config"].(fields); c["stamp_duty_rate"] != 0.001 || c["stamp_duty_mode"] != nil {
		t.Fatal("legacy changed", c)
	}
	now := &evidence{j: &job.BacktestJob{Config: job.DefaultConfig()}, report: &report.PerformanceReport{}, complete: true, engine: engine}
	now.j.Config.StampDutyMode = "historical"
	now.j.Config.StampDutyVersion = job.HistoricalStampDutyVersion
	now.j.Config.StampDutyRate = 0
	if c := now.summary()["config"].(fields); c["stamp_duty_rate"] != nil || c["stamp_duty_version"] != job.HistoricalStampDutyVersion || c["stamp_duty_mode"] != "historical" {
		t.Fatal("historical shown as fixed", c)
	}
	for _, pair := range [][2]*evidence{{old, now}, {now, old}} {
		reasons, _ := compareInputs(pair[0], pair[1], nil)
		if !slices.Contains(reasons, "config:stamp_duty_mode") || !slices.Contains(reasons, "config:stamp_duty_version") {
			t.Fatal(reasons)
		}
	}
}
