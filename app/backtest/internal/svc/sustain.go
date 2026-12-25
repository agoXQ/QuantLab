package svc

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"os"
	"time"

	"github.com/agoXQ/QuantLab/app/backtest/domain/backtestjob"
	market "github.com/agoXQ/QuantLab/app/market/infrastructure/postgres"
)

func largeReplay(j *backtestjob.BacktestJob) bool {
	return j != nil && len(j.Universe) >= 1000 && j.Range.End.Sub(j.Range.Start) >= 90*24*time.Hour
}
func warmResult(e error) string {
	switch {
	case e == nil:
		return "ok"
	case errors.Is(e, context.Canceled):
		return "canceled"
	case errors.Is(e, context.DeadlineExceeded):
		return "timeout"
	default:
		return "failed"
	}
}
func warmDelay(period, previous time.Duration, err error) time.Duration {
	if err == nil {
		return period
	}
	return min(2*previous, 6*period)
}
func warmLoop(ctx context.Context, period time.Duration, work func(context.Context) error) {
	delay := period
	for ctx.Err() == nil {
		started := time.Now()
		c, cancel := context.WithTimeout(ctx, 4*time.Minute)
		err := work(c)
		cancel()
		delay = warmDelay(period, delay, err)
		log.Printf("coverage stage=refresh elapsed=%s result=%s next=%s", time.Since(started), warmResult(err), delay)
		select {
		case <-ctx.Done():
			return
		case <-time.After(delay):
		}
	}
}
func warmMarket(ctx context.Context, db *sql.DB) error {
	rows, err := db.QueryContext(ctx, "select stock_code from security where status='LISTED' and asset_type='STOCK' order by stock_code")
	if err != nil {
		return err
	}
	defer rows.Close()
	var codes []string
	for rows.Next() {
		var c string
		if err = rows.Scan(&c); err != nil {
			return err
		}
		codes = append(codes, c)
	}
	if err = rows.Err(); err != nil {
		return err
	}
	if len(codes) < 1000 {
		return fmt.Errorf("incomplete market")
	}
	// Exercise the same default research request as the two production strategies.
	for _, start := range []string{"2020-01-01", "2025-01-01", "2025-10-01"} {
		j := &backtestjob.BacktestJob{Universe: codes, DataVersion: "tushare-daily-raw-v1"}
		j.Range.Start, _ = time.Parse(time.DateOnly, start)
		j.Range.End, _ = time.Parse(time.DateOnly, "2025-12-31")
		j.Config.LookbackBars = 60
		j.Config.RequiresAmount = true
		j.Config.Adjustment = "none"
		poolStart := time.Now()
		c, p, err := market.HistoricalPool(ctx, codes, start, "2025-12-31")
		log.Printf("coverage stage=pool start=%s elapsed=%s result=%s", start, time.Since(poolStart), warmResult(err))
		if err != nil {
			return err
		}
		j.Universe = p
		before := time.Now()
		x, err := market.WarmCoverage(c, db, Coverage(j))
		log.Printf("coverage stage=scan start=%s elapsed=%s result=%s", start, time.Since(before), warmResult(err))
		if err != nil {
			return err
		}
		if x == nil || x.Fingerprint == "" || (!x.Ready && x.Reason != "PRICE_GAP") {
			return fmt.Errorf("incomplete proof")
		}
		log.Printf("coverage warm start=%s elapsed=%v missing=%d", start, time.Since(before), x.Missing)
	}
	return nil
}
func (s *ServiceContext) startWarm() {
	if s.MarketDataDB == nil || os.Getenv("QL_WARM_MARKET") != "1" {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	s.warmCancel = cancel
	s.warmDone = make(chan struct{})
	go func() {
		defer close(s.warmDone)
		warmLoop(ctx, 5*time.Minute, func(c context.Context) error { return warmMarket(c, s.MarketDataDB) })
	}()
}
