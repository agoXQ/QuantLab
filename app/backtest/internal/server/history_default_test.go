package server

import (
	job "github.com/agoXQ/QuantLab/app/backtest/domain/backtestjob"
	"testing"
)

func TestDefaultBeforeSnapshot(t *testing.T) {
	j := &job.BacktestJob{DataVersion: "tushare-daily-raw-v1"}
	if !historicalDefault(j, "research", nil, "none") {
		t.Fatal("resolved inputs have no adjustment before PrepareSnapshot")
	}
	j.Config.Adjustment = "none"
	if historicalDefault(j, "strict", nil, "none") || historicalDefault(j, "research", []string{"600000"}, "none") || historicalDefault(j, "research", nil, "pre") {
		t.Fatal("wrong override")
	}
}
