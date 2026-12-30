package frozen

import (
	"testing"

	j "github.com/agoXQ/QuantLab/app/backtest/domain/backtestjob"
)

func TestRunFilterProof(t *testing.T) {
	b := &j.BacktestJob{Formula: "FILTER(C>O,2)"}
	legacy, _ := proof(b)
	b.Config.FilterMode = "run_start_v1"
	b.Config.FilterStart = "2026-12-01"
	first, _ := proof(b)
	b.Config.FilterStart = "2026-12-02"
	next, _ := proof(b)
	if first == legacy || first == next {
		t.Fatal("unbound run start")
	}
}
