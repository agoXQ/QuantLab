package frozen

import (
	"testing"

	j "github.com/agoXQ/QuantLab/app/backtest/domain/backtestjob"
)

func TestPhaseOneFrozenRules(t *testing.T) {
	job := &j.BacktestJob{Formula: "C>0", FormulaProfile: "tdx_daily_v1"}
	job.Config.DependencyDigest = "v3-test"
	a, _ := proof(job)
	job.Config.BuyRule = "C>10"
	b, _ := proof(job)
	if a == b {
		t.Fatal("modified rules accepted with stale dependency digest")
	}
}
