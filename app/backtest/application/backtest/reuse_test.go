package backtest

import (
	"context"
	"encoding/json"
	"fmt"
	job "github.com/agoXQ/QuantLab/app/backtest/domain/backtestjob"
	domexec "github.com/agoXQ/QuantLab/app/backtest/domain/executor"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

type calls struct{ n atomic.Int32 }

func (c *calls) Execute(ctx context.Context, q domexec.Request) (*domexec.Result, error) {
	c.n.Add(1)
	return &domexec.Result{Signals: []domexec.Signal{{StockCode: "A", Score: 1}}}, nil
}
func TestFrozenReuse(t *testing.T) {
	c := &calls{}
	s := &service{deps: Dependencies{Executor: c}}
	j := job.BacktestJob{Generation: 1, UserID: 1, Universe: []string{"A"}, FormulaProfile: "tdx_daily_v1"}
	if err := json.Unmarshal([]byte(`{"snapshot_format":2,"snapshot_id":"sha256:`+strings.Repeat("a", 64)+`","lookback_bars":60}`), &j.Config); err != nil {
		t.Fatal(err)
	}
	day := time.Date(2024, 1, 2, 0, 0, 0, 0, time.UTC)
	formula := "CLOSE > MA(CLOSE,5)"
	run := func(want int32) {
		a, e := s.executeStrategy(t.Context(), &j, formula, day, nil, nil)
		if e != nil || len(a) != 1 || a[0].Score != 1 || c.n.Load() != want {
			t.Fatalf("evaluations=%d want=%d result=%v %v", c.n.Load(), want, a, e)
		}
		a[0].Score = 0
	}
	run(1)
	j.ID++
	run(1)
	day = day.AddDate(0, 0, 1)
	run(2)
	j.UserID++
	run(3)
	j.Config.LookbackBars++
	run(4)
	formula = "CLOSE > MA(CLOSE,6)"
	run(5)
	formula = "POSITION > 0"
	run(6)
	run(7)
	formula = "RANDOM()"
	run(8)
	run(9)
	j.Generation = 0
	formula = "CLOSE"
	run(10)
	run(11)
}

type splitProbe struct {
	entered chan int
	resume  chan struct{}
}

func (p *splitProbe) Execute(c context.Context, q domexec.Request) (*domexec.Result, error) {
	p.entered <- len(q.Universe)
	select {
	case <-c.Done():
		return nil, c.Err()
	case <-p.resume:
	}
	out := &domexec.Result{}
	for _, code := range q.Universe {
		out.Signals = append(out.Signals, domexec.Signal{StockCode: code})
	}
	return out, nil
}
func TestPureMarketSplit(t *testing.T) {
	p := &splitProbe{make(chan int, 3), make(chan struct{})}
	s := &service{deps: Dependencies{Executor: p}}
	j := &job.BacktestJob{Generation: 1, UserID: 1, FormulaProfile: "tdx_daily_v1"}
	j.Config.SnapshotFormat = 2
	j.Config.SnapshotID = "sha256:" + strings.Repeat("a", 64)
	for i := range 5521 {
		j.Universe = append(j.Universe, fmt.Sprintf("%06d", i))
	}
	day := time.Now()
	done := make(chan []domexec.Signal, 1)
	go func() { v, _ := s.executeStrategy(t.Context(), j, "CLOSE > MA(CLOSE,5)", day, nil, nil); done <- v }()
	size := 0
	for range 2 {
		select {
		case n := <-p.entered:
			size += n
		case <-time.After(time.Second):
			close(p.resume)
			t.Fatal("stock work not concurrent")
		}
	}
	close(p.resume)
	out := <-done
	if size != len(j.Universe) || len(out) != size {
		t.Fatal(size, len(out))
	}
	for i, v := range out {
		if v.StockCode != j.Universe[i] {
			t.Fatal("unstable merge", i)
		}
	}
}

type cacheProbe struct{ shared bool }

func (p *cacheProbe) Execute(_ context.Context, q domexec.Request) (*domexec.Result, error) {
	p.shared = q.RuntimeCache != nil
	return &domexec.Result{}, nil
}
func TestSingleFrozenRuleDoesNotBuildSharedCache(t *testing.T) {
	p := &cacheProbe{}
	s := &service{deps: Dependencies{Executor: p}}
	j := &job.BacktestJob{Universe: []string{"A"}, Formula: "C>MA(C,5)"}
	j.Config.SnapshotID = "pinned"
	for _, ranking := range []string{"", "C"} {
		j.Config.RankingRule = ranking
		_, err := s.executeStrategy(t.Context(), j, j.Formula, time.Now(), nil, map[string]any{})
		if err != nil || p.shared != (ranking != "") {
			t.Fatalf("ranking=%q shared=%v err=%v", ranking, p.shared, err)
		}
	}
}
