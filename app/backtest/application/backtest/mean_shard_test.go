package backtest

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	job "github.com/agoXQ/QuantLab/app/backtest/domain/backtestjob"
	ex "github.com/agoXQ/QuantLab/app/backtest/domain/executor"
)

type meanShardProbe struct{ split bool }

func (p meanShardProbe) Execute(ctx context.Context, q ex.Request) (*ex.Result, error) {
	first := q.Universe[0]
	if q.Formula == "MA(CLOSE,5)>0" {
		if q.RuntimeCache[ex.DailyMeanKey] != nil {
			return nil, fmt.Errorf("cache survived day for %s", first)
		}
		q.RuntimeCache[ex.DailyMeanKey] = first
		q.RuntimeCache["full_series"] = true
	} else {
		if q.RuntimeCache[ex.DailyMeanKey] != first {
			return nil, fmt.Errorf("lost mean cache for %s", first)
		}
		if p.split && q.RuntimeCache["full_series"] != nil {
			return nil, fmt.Errorf("forwarded other mutable data for %s", first)
		}
	}
	out := &ex.Result{}
	for _, code := range q.Universe {
		out.Signals = append(out.Signals, ex.Signal{StockCode: code})
	}
	return out, nil
}

func TestDailyMeanShardOwnership(t *testing.T) {
	for _, n := range []int{4095, 4096, 4097} {
		t.Run(fmt.Sprint(n), func(t *testing.T) {
			s := &service{deps: Dependencies{Executor: meanShardProbe{n >= 4096}}}
			j := &job.BacktestJob{Generation: 1, UserID: 1, FormulaProfile: "tdx_daily_v1"}
			j.Config.SnapshotFormat = 2
			j.Config.SnapshotID = "sha256:" + strings.Repeat("b", 64)
			for i := range n {
				j.Universe = append(j.Universe, fmt.Sprintf("%06d", i))
			}
			for d := range 2 {
				scratch := map[string]any{}
				for _, rule := range []string{"MA(CLOSE,5)>0", "MA(CLOSE,5)>1"} {
					got, err := s.executeStrategy(t.Context(), j, rule, time.Date(2025, 1, d+1, 0, 0, 0, 0, time.UTC), nil, scratch)
					if err != nil || len(got) != n {
						t.Fatalf("n=%d %s: %v count %d", n, rule, err, len(got))
					}
					for i, sig := range got {
						if sig.StockCode != j.Universe[i] {
							t.Fatalf("signal %d: %s", i, sig.StockCode)
						}
					}
				}
			}
		})
	}
}
