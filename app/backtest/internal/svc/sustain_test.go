package svc

import (
	"context"
	"fmt"
	"github.com/agoXQ/QuantLab/app/backtest/domain/backtestjob"
	market "github.com/agoXQ/QuantLab/app/market/infrastructure/postgres"
	"os"
	"testing"
	"time"
)

func TestLongWindow(t *testing.T) {
	j := &backtestjob.BacktestJob{Universe: make([]string, 4205)}
	j.Range.Start = time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
	j.Range.End = j.Range.Start.AddDate(6, 0, -1)
	if !largeReplay(j) {
		t.Fatal("six-year budget missing")
	}
	j.Universe = j.Universe[:1]
	if largeReplay(j) {
		t.Fatal("short job extended")
	}
}
func TestWarmSerial(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	calls := 0
	warmLoop(ctx, time.Millisecond, func(c context.Context) error {
		calls++
		if calls == 1 {
			return context.DeadlineExceeded
		}
		cancel()
		return nil
	})
	if calls != 2 {
		t.Fatal(calls)
	}
}

func TestFrozenSeries(t *testing.T) {
	if os.Getenv("QL_CHECK_SERIES") != "yes" {
		t.Skip()
	}
	c := make([]string, 1000)
	for i := range c {
		c[i] = fmt.Sprintf("%06d", i)
	}
	_, pool, e := market.HistoricalPool(t.Context(), c, "2020-01-01", "2025-12-31")
	if e != nil || len(pool) < 5388 {
		t.Fatalf("series invalid: %v %d", e, len(pool))
	}
}

func TestRefreshBackoff(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	start := time.Now()
	n := 0
	warmLoop(ctx, 30*time.Millisecond, func(c context.Context) error {
		n++
		if n == 2 {
			cancel()
		}
		return context.DeadlineExceeded
	})
	if time.Since(start) < 60*time.Millisecond {
		t.Error("immediate retry without backoff")
	}
}
func TestWarmDelayReset(t *testing.T) {
	d := 5 * time.Minute
	for _, n := range []int{10, 20, 30, 30, 5} {
		var e error = context.DeadlineExceeded
		if n == 5 {
			e = nil
		}
		d = warmDelay(5*time.Minute, d, e)
		if d != time.Duration(n)*time.Minute {
			t.Fatal(d)
		}
	}
}
