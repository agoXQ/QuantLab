package main

import (
	"context"
	"database/sql"
	"flag"
	"github.com/agoXQ/QuantLab/app/market/infrastructure/postgres/market_ingest"
	_ "github.com/lib/pq"
	"log"
	"os"
	"time"
)

func main() {
	month := flag.String("month", "", "single month YYYY-MM, default recent 250 trading days")
	check := flag.String("verify", "", "read-only monthly comparison: symbol,start,end")
	flag.Parse()
	dsn := os.Getenv("CHART_REFRESH_DSN")
	if dsn == "" || flag.NArg() != 0 {
		log.Fatal("require CHART_REFRESH_DSN and optional -month")
	}
	db, e := sql.Open("postgres", dsn)
	if e != nil {
		log.Fatal(e)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Minute)
	defer cancel()
	if *check != "" {
		if e := verify(ctx, db, *check); e != nil {
			log.Fatal(e)
		}
		return
	}
	var months []time.Time
	if *month != "" {
		d, e := time.Parse("2006-01", *month)
		if e != nil {
			log.Fatal(e)
		}
		months = append(months, d)
	} else {
		rows, e := db.QueryContext(ctx, `select distinct date_trunc('month',trade_date::timestamp)::date m from
 (select distinct trade_date from market_ingest.daily_revision where source='daoshare' and dataset='daily' order by trade_date desc limit 250) days order by m desc`)
		if e != nil {
			log.Fatal(e)
		}
		for rows.Next() {
			var d time.Time
			if e = rows.Scan(&d); e != nil {
				log.Fatal(e)
			}
			months = append(months, d)
		}
		if e = rows.Err(); e != nil {
			log.Fatal(e)
		}
		rows.Close()
		if len(months) == 0 {
			log.Fatal("no published days")
		}
	}
	for _, d := range months {
		start := time.Now()
		bounded, stop := context.WithTimeout(ctx, 5*time.Minute)
		changed, e := marketingest.RefreshChartMonth(bounded, db, d)
		stop()
		if e != nil {
			log.Fatal(d, e)
		}
		log.Printf("month=%s refreshed=%v elapsed=%v", d.Format("2006-01"), changed, time.Since(start))
		if changed {
			time.Sleep(time.Second)
		}
	}
}
