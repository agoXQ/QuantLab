// market-sync updates the same PostgreSQL tables read by the market service.
package main

import (
	"context"
	"database/sql"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/agoXQ/QuantLab/app/market/application/dailysync"
	"github.com/agoXQ/QuantLab/app/market/infrastructure/postgres"
	"github.com/agoXQ/QuantLab/app/market/infrastructure/provider/tushare"
	_ "github.com/lib/pq"
)

func main() {
	if err := run(); err != nil {
		log.Print(err)
		os.Exit(1)
	}
}
func run() error {
	zone := time.FixedZone("Asia/Shanghai", 8*3600)
	now := time.Now().In(zone)
	defaultEnd := now.Format("2006-01-02")
	if now.Hour() < 19 {
		defaultEnd = now.AddDate(0, 0, -1).Format("2006-01-02")
	}
	start := flag.String("start", now.AddDate(-3, 0, 0).Format("2006-01-02"), "inclusive history start (YYYY-MM-DD); keep fixed for scheduled runs")
	end := flag.String("end", defaultEnd, "inclusive end (defaults to today after 19:00 Shanghai, yesterday otherwise)")
	refresh := flag.Int("refresh-days", 7, "re-fetch recent calendar days for corrections; 0 skips completed dates")
	interval := flag.Duration("request-interval", 2*time.Second, "minimum interval between every Tushare request")
	budget := flag.Int("daily-request-budget", 7800, "persisted daily request cap, max 7800 to leave headroom below 8000")
	attempts := flag.Int("attempts", 3, "attempts per source operation")
	timeout := flag.Duration("timeout", 12*time.Hour, "whole job deadline")
	flag.Parse()
	first, err := time.Parse("2006-01-02", *start)
	if err != nil {
		return fmt.Errorf("invalid start date")
	}
	last, err := time.Parse("2006-01-02", *end)
	if err != nil {
		return fmt.Errorf("invalid end date")
	}
	if *budget < 1 || *budget > 7800 || first.After(last) || *refresh < 0 || *interval < 2*time.Second || *attempts < 1 || *timeout <= 0 {
		return fmt.Errorf("invalid sync arguments")
	}
	if last.Format("2006-01-02") > defaultEnd {
		return fmt.Errorf("end date exceeds safe publication cutoff %s", defaultEnd)
	}
	dsn := os.Getenv("MARKET_SYNC_DSN")
	if dsn == "" {
		return fmt.Errorf("MARKET_SYNC_DSN is required (quantlab_market_data database)")
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	ctx, cancel := context.WithTimeout(ctx, *timeout)
	defer cancel()
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		return fmt.Errorf("open market database failed")
	}
	defer db.Close()
	db.SetMaxOpenConns(2)
	db.SetMaxIdleConns(2)
	if err = db.PingContext(ctx); err != nil {
		return fmt.Errorf("cannot connect to market database; check MARKET_SYNC_DSN")
	}
	store, err := postgres.NewDailySyncStore(ctx, db)
	if err != nil {
		return err
	}
	defer store.Close()
	client, err := tushare.NewClient(os.Getenv("TUSHARE_TOKEN"), tushare.WithRequestInterval(*interval), tushare.WithBeforeRequest(func(ctx context.Context) error { return store.ReserveRequest(ctx, *budget) }))
	if err != nil {
		return err
	}
	log.Printf("market sync start=%s end=%s dataset=%s", *start, *end, dailysync.Version)
	if err = dailysync.Run(ctx, tushare.NewProvider(client), store, dailysync.Options{Start: first, End: last, RefreshDays: *refresh, Attempts: *attempts, RetryDelay: 30 * time.Second, Logf: log.Printf}); err != nil {
		return err
	}
	log.Print("market sync complete")
	return nil
}
