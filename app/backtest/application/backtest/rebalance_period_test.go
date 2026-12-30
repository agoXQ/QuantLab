package backtest

import (
	"testing"
	"time"

	"github.com/agoXQ/QuantLab/app/backtest/domain/backtestjob"
	vo "github.com/agoXQ/QuantLab/app/backtest/domain/valueobject"
)

func TestFirstSessionConsumesRebalancePeriod(t *testing.T) {
	for freq, expected := range map[vo.RebalanceFrequency][]bool{
		vo.RebalanceMonthly: {true, false, false, true},
		vo.RebalanceWeekly:  {true, false, true, true},
		vo.RebalanceDaily:   {true, true, true, true},
	} {
		j := &backtestjob.BacktestJob{}
		j.Config.ExecutionMode = vo.ExecutionModeRebalance
		trigger := newRebalanceTrigger(freq)
		first := time.Date(2024, 1, 2, 0, 0, 0, 0, time.UTC)
		for i, days := range []int{0, 1, 6, 30} {
			if got := shouldEvaluateStrategy(j, i, first.AddDate(0, 0, days), trigger); got != expected[i] {
				t.Errorf("%s session %d evaluated=%t", freq, i, got)
			}
		}
	}
}
