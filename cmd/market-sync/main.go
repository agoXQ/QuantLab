// market-sync updates the same PostgreSQL tables read by the market service.
package main

import (
	"context"
	"database/sql"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/agoXQ/QuantLab/app/market/application/dailysync"
	"github.com/agoXQ/QuantLab/app/market/domain/valueobject"
	"github.com/agoXQ/QuantLab/app/market/infrastructure/postgres"
	"github.com/agoXQ/QuantLab/app/market/infrastructure/postgres/market_ingest"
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
	providerName := flag.String("provider", "tushare", "upstream account: tushare or daoshare")
	interval := flag.Duration("request-interval", 2*time.Second, "minimum interval between every Tushare request")
	budget := flag.Int("daily-request-budget", 7800, "persisted daily request cap, max 7800 to leave headroom below 8000")
	attempts := flag.Int("attempts", 3, "attempts per source operation")
	timeout := flag.Duration("timeout", 12*time.Hour, "whole job deadline")
	prefix := flag.String("history-symbol", "", "stage an unadjusted listing-to-overlap prefix for one qualified security")
	flag.Parse()
	first, err := time.Parse("2006-01-02", *start)
	if err != nil {
		return fmt.Errorf("invalid start date")
	}
	last, err := time.Parse("2006-01-02", *end)
	if err != nil {
		return fmt.Errorf("invalid end date")
	}
	minInterval := 2 * time.Second
	switch *providerName {
	case "daoshare":
		minInterval = 350 * time.Millisecond
	case "tushare":
	default:
		return fmt.Errorf("invalid market sync provider")
	}
	if *budget < 1 || *budget > 7800 || first.After(last) || *refresh < 0 || *interval < minInterval || *attempts < 1 || *timeout <= 0 {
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
	if *prefix != "" {
		return stageHistory(ctx, db, *prefix, first, last, *providerName, *interval, *budget)
	}
	store, err := postgres.NewDailySyncStore(ctx, db)
	if err != nil {
		return err
	}
	defer store.Close()
	token := os.Getenv("TUSHARE_TOKEN")
	options := []tushare.Option{tushare.WithRequestInterval(*interval)}
	if *providerName == "daoshare" {
		token = os.Getenv("DAOSHARE_API_KEY")
		if token == "" {
			return fmt.Errorf("DAOSHARE_API_KEY is required for the DaoShare provider")
		}
		if err := marketingest.EnsureDashboardSchema(ctx, db); err != nil {
			return err
		}
		options = append(options,
			tushare.WithEndpoint("https://teajoin.com"),
			tushare.WithHTTPClient(&http.Client{Timeout: 30 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}),
			tushare.WithBeforeRequest(func(ctx context.Context) error { return marketingest.ReserveDaoShare(ctx, db, *budget) }),
		)
	} else {
		options = append(options, tushare.WithBeforeRequest(func(ctx context.Context) error { return store.ReserveRequest(ctx, *budget) }))
	}
	client, err := tushare.NewClient(token, options...)
	if err != nil {
		return err
	}
	report := func(format string, args ...any) {
		log.Print(strings.ReplaceAll(fmt.Sprintf(format, args...), token, "[redacted]"))
	}
	report("market sync start=%s end=%s dataset=%s provider=%s", *start, *end, dailysync.Version, *providerName)
	source := tushare.NewProvider(client)
	opts := dailysync.Options{Start: first, End: last, RefreshDays: *refresh, Attempts: *attempts, RetryDelay: 30 * time.Second, Logf: report}
	if *providerName == "daoshare" {
		opts.Sessions, err = daoShareSessions(ctx, source, first, last)
		if err != nil {
			return fmt.Errorf("load DaoShare trade calendar: %s", strings.ReplaceAll(err.Error(), token, "[redacted]"))
		}
		report("verified open sessions=%d", len(opts.Sessions))
	}
	if err = dailysync.Run(ctx, source, store, opts); err != nil {
		return fmt.Errorf("%s", strings.ReplaceAll(err.Error(), token, "[redacted]"))
	}
	log.Print("market sync complete")
	return nil
}

// Use bounded date windows and verify every calendar day was returned. An
// incomplete calendar cannot turn a missing trading session into a holiday.
func daoShareSessions(ctx context.Context, provider *tushare.Provider, first, last time.Time) (map[string]bool, error) {
	sessions := make(map[string]bool)
	for from := first; !from.After(last); {
		to := from.AddDate(1, 0, -1)
		if to.After(last) {
			to = last
		}
		calendar, err := provider.FetchCalendar(ctx, valueobject.MarketCN, valueobject.DateRange{Start: from, End: to})
		if err != nil {
			return nil, err
		}
		seen := make(map[string]bool, len(calendar))
		for _, day := range calendar {
			date := day.TradeDate.Format(time.DateOnly)
			if day.TradeDate.Before(from) || day.TradeDate.After(to) || seen[date] {
				return nil, fmt.Errorf("unexpected calendar date %s", date)
			}
			seen[date] = true
			if day.IsOpen {
				sessions[date] = true
			}
		}
		for day := from; !day.After(to); day = day.AddDate(0, 0, 1) {
			if date := day.Format(time.DateOnly); !seen[date] {
				return nil, fmt.Errorf("missing calendar date %s", date)
			}
		}
		from = to.AddDate(0, 0, 1)
	}
	return sessions, nil
}
