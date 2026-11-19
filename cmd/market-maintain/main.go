// market-maintain runs low-frequency metadata jobs independently of daily bars.
package main

import (
	"context"
	"database/sql"
	"flag"
	"fmt"
	"github.com/agoXQ/QuantLab/app/market/domain/valueobject"
	"github.com/agoXQ/QuantLab/app/market/infrastructure/postgres"
	"github.com/agoXQ/QuantLab/app/market/infrastructure/provider/tushare"
	_ "github.com/lib/pq"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"
)

func main() {
	if err := run(); err != nil {
		log.Print(err)
		os.Exit(1)
	}
}
func run() error {
	task := flag.String("task", "", "securities, calendar or factors")
	status := flag.String("status", "L", "stock_basic lifecycle status: L/D/P")
	start := flag.String("start", "2023-01-01", "inclusive history lower bound")
	endpoint := flag.String("endpoint", "", "optional Tushare gateway override for integration testing")
	interval := flag.Duration("request-interval", 0, "request spacing; defaults: factors 3601s, metadata 65s")
	flag.Parse()
	if *task != "securities" && *task != "calendar" && *task != "factors" {
		return fmt.Errorf("invalid task")
	}
	if *interval == 0 {
		*interval = 65 * time.Second
		if *task == "factors" {
			*interval = 3601 * time.Second
		}
	}
	if err := validateInterval(*task, *interval); err != nil {
		return err
	}
	first, err := time.Parse("2006-01-02", *start)
	if err != nil {
		return err
	}
	zone := time.FixedZone("Asia/Shanghai", 8*3600)
	now := time.Now().In(zone)
	end, _ := time.Parse("2006-01-02", now.AddDate(0, 0, -1).Format("2006-01-02"))
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	ctx, cancel := context.WithTimeout(ctx, 6*time.Hour)
	defer cancel()
	if os.Getenv("MARKET_SYNC_DSN") == "" {
		return fmt.Errorf("MARKET_SYNC_DSN required")
	}
	db, err := sql.Open("postgres", os.Getenv("MARKET_SYNC_DSN"))
	if err != nil {
		return err
	}
	defer db.Close()
	db.SetMaxOpenConns(2)
	conn, err := db.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	// This short-lived command closes the entire pool on exit, releasing its lock.
	lock := int64(734819205)
	api := "stock_basic"
	if *task == "calendar" {
		lock++
		api = "trade_cal"
	}
	if *task == "factors" {
		lock += 2
		api = "adj_factor"
	}
	var acquired bool
	if err = conn.QueryRowContext(ctx, `SELECT pg_try_advisory_lock($1)`, lock).Scan(&acquired); err != nil {
		return err
	}
	if !acquired {
		return fmt.Errorf("maintenance task already running")
	}
	if err = postgres.EnsureSchema(ctx, db); err != nil {
		return err
	}
	_, err = db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS market_maintenance_progress(job TEXT PRIMARY KEY,completed_at TIMESTAMPTZ NOT NULL DEFAULT NOW());
 CREATE TABLE IF NOT EXISTS market_adjustment_factor(stock_code VARCHAR(32) NOT NULL,trade_date DATE NOT NULL,adj_factor DOUBLE PRECISION NOT NULL CHECK(adj_factor>0),updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),PRIMARY KEY(stock_code,trade_date));
 CREATE TABLE IF NOT EXISTS market_factor_day(trade_date DATE PRIMARY KEY,completed_at TIMESTAMPTZ NOT NULL DEFAULT NOW());
 CREATE TABLE IF NOT EXISTS market_maintenance_request(api TEXT PRIMARY KEY,last_call TIMESTAMPTZ NOT NULL);`)
	if err != nil {
		return err
	}
	log.Printf("maintenance task=%s request_interval=%s", *task, interval.String())
	client, err := tushare.NewClient(os.Getenv("TUSHARE_TOKEN"), tushare.WithEndpoint(resolveEndpoint(*endpoint)), tushare.WithRequestInterval(*interval), tushare.WithBeforeRequest(func(ctx context.Context) error {
		var reserved string
		err := db.QueryRowContext(ctx, `INSERT INTO market_maintenance_request(api,last_call) VALUES($1,NOW()) ON CONFLICT(api) DO UPDATE SET last_call=NOW() WHERE market_maintenance_request.last_call<NOW()-($2 * INTERVAL '1 second') RETURNING api`, api, interval.Seconds()).Scan(&reserved)
		if err == sql.ErrNoRows {
			return fmt.Errorf("%s cooldown active; retry later", api)
		}
		return err
	}))
	if err != nil {
		return err
	}
	p := tushare.NewProvider(client)
	done := func(job string) error {
		_, err := db.ExecContext(ctx, `INSERT INTO market_maintenance_progress(job) VALUES($1) ON CONFLICT(job) DO UPDATE SET completed_at=NOW()`, job)
		return err
	}
	switch *task {
	case "securities":
		var recent bool
		if err = db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM market_maintenance_progress WHERE job=$1 AND (completed_at AT TIME ZONE 'Asia/Shanghai')::date=(NOW() AT TIME ZONE 'Asia/Shanghai')::date)`, "securities-"+*status).Scan(&recent); err != nil {
			return err
		}
		if recent {
			log.Printf("securities status=%s already completed today", *status)
			return nil
		}
		items, err := p.FetchSecuritiesStatus(ctx, *status)
		if err != nil {
			return err
		}
		if *status == "L" && len(items) == 0 {
			return fmt.Errorf("empty listed security master")
		}
		for _, s := range items {
			s.Normalize()
		}
		if err = postgres.NewSecurityRepository(db).BulkUpsert(ctx, items); err != nil {
			return err
		}
		log.Printf("securities status=%s rows=%d", *status, len(items))
		return done("securities-" + *status)
	case "calendar":
		for year := first.Year(); year <= now.Year()+1; year++ {
			job := fmt.Sprintf("calendar-%d", year)
			var recent bool
			if err = db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM market_maintenance_progress WHERE job=$1 AND completed_at>NOW()-INTERVAL '28 days')`, job).Scan(&recent); err != nil {
				return err
			}
			if recent {
				continue
			}
			from := time.Date(year, 1, 1, 0, 0, 0, 0, time.UTC)
			to := from.AddDate(1, 0, -1)
			days, err := p.FetchCalendar(ctx, valueobject.MarketCN, valueobject.DateRange{Start: from, End: to})
			if err != nil {
				return err
			}
			expected := int(to.Sub(from).Hours()/24) + 1
			seen := map[string]bool{}
			for _, d := range days {
				if d.TradeDate.Before(from) || d.TradeDate.After(to) || seen[d.TradeDate.Format("20060102")] {
					return fmt.Errorf("invalid calendar response")
				}
				seen[d.TradeDate.Format("20060102")] = true
			}
			if len(seen) != expected {
				return fmt.Errorf("incomplete calendar year=%d rows=%d", year, len(days))
			}
			if err = postgres.NewCalendarRepository(db).BulkUpsert(ctx, days); err != nil {
				return err
			}
			if err = done(job); err != nil {
				return err
			}
			log.Printf("calendar year=%d rows=%d", year, len(days))
		}
	case "factors":
		// Query only dates already observed in our raw daily dataset. Unfinished
		// days remain pending, and the latest seven days refresh vendor corrections.
		rows, err := db.QueryContext(ctx, `SELECT DISTINCT b.trade_date FROM market_bar b LEFT JOIN market_factor_day f ON f.trade_date=b.trade_date WHERE b.period='day' AND b.trade_date BETWEEN $1 AND $2 AND (f.trade_date IS NULL OR b.trade_date >= $2::date-6) ORDER BY b.trade_date`, first, end)
		if err != nil {
			return err
		}
		var dates []time.Time
		for rows.Next() {
			var d time.Time
			if err = rows.Scan(&d); err != nil {
				rows.Close()
				return err
			}
			dates = append(dates, d)
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return err
		}
		for _, date := range dates {
			factors, err := p.FetchDailyFactors(ctx, date)
			if err != nil {
				return err
			}
			if len(factors) == 0 {
				return fmt.Errorf("empty factors date=%s", date.Format("2006-01-02"))
			}
			tx, err := db.BeginTx(ctx, nil)
			if err != nil {
				return err
			}
			for code, factor := range factors {
				_, err = tx.ExecContext(ctx, `INSERT INTO market_adjustment_factor(stock_code,trade_date,adj_factor) VALUES($1,$2,$3) ON CONFLICT(stock_code,trade_date) DO UPDATE SET adj_factor=EXCLUDED.adj_factor,updated_at=NOW()`, code, date, factor)
				if err != nil {
					break
				}
			}
			if err == nil {
				var missing int
				err = tx.QueryRowContext(ctx, `SELECT COUNT(DISTINCT b.stock_code) FROM market_bar b LEFT JOIN market_adjustment_factor a ON a.stock_code=b.stock_code AND a.trade_date=b.trade_date WHERE b.period='day' AND b.trade_date=$1 AND a.stock_code IS NULL`, date).Scan(&missing)
				if err == nil && missing > 0 {
					err = fmt.Errorf("missing factors: %d", missing)
				}
			}
			if err == nil {
				_, err = tx.ExecContext(ctx, `INSERT INTO market_factor_day(trade_date) VALUES($1) ON CONFLICT(trade_date) DO UPDATE SET completed_at=NOW()`, date)
			}
			if err != nil {
				tx.Rollback()
				return err
			}
			if err = tx.Commit(); err != nil {
				return err
			}
			log.Printf("factors date=%s rows=%d", date.Format("2006-01-02"), len(factors))
		}
	}
	return nil
}

func resolveEndpoint(endpoint string) string {
	if endpoint == "" {
		return "https://api.tushare.pro"
	}
	return endpoint
}

func validateInterval(task string, interval time.Duration) error {
	minimum := 65 * time.Second
	if task == "factors" {
		minimum = 3601 * time.Second
	}
	if interval < minimum {
		return fmt.Errorf("%s request interval must be at least %s", task, minimum)
	}
	return nil
}
