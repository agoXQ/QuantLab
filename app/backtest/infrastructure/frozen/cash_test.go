package frozen

import (
	"testing"

	j "github.com/agoXQ/QuantLab/app/backtest/domain/backtestjob"
)

func TestFrozenCashInputs(t *testing.T) {
	a := &j.BacktestJob{InitialCapital: 1000, Config: j.DefaultConfig()}
	old, _ := proof(a)
	a.Config.SettlementVersion = "cash_v1"
	base, _ := proof(a)
	if old == base {
		t.Error("unversioned proof reused")
	}
	a.InitialCapital++
	changed, _ := proof(a)
	if changed == base {
		t.Error("capital not bound")
	}
	a.InitialCapital--
	a.Config.MaxPositionCount++
	changed, _ = proof(a)
	if changed == base {
		t.Error("position count not bound")
	}
}
