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
