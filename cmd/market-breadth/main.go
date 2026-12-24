// market-breadth defaults to a read-only coverage audit.
package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"flag"
	"github.com/agoXQ/QuantLab/app/market/infrastructure/postgres/breadth"
	"github.com/agoXQ/QuantLab/app/market/infrastructure/provider/tushare"
	_ "github.com/lib/pq"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"time"
)

func main() {
	from := flag.String("from", "1990-01-01", "coverage start")
	to := flag.String("to", "", "last trade date (YYYY-MM-DD)")
	bundle := flag.String("offline-bundle", "", "verified input manifest SHA-256 (breadthfeed build)")
	history := flag.Bool("history", false, "verify missing historical rosters against stock_basic")
	ready := flag.Bool("when-ready", false, "scheduled daily publication after required batches arrive")
	daily := flag.Bool("daily", false, "publish from local market tables after close")
	audit := flag.Bool("plan", false, "read-only pinned coverage plan")
	points := flag.Int("points", 60, "display sessions (1-60)")
	limit := flag.Int("max-requests", 500, "approved plan request ceiling")
	fetch := flag.String("fetch", "", "JSON file containing selected plan gaps (isolated DB only)")
	evidence := flag.String("evidence", "", "reviewed history JSON file (isolated DB only)")
	expected := flag.String("evidence-sha256", "", "reviewed canonical history digest")
	approved := flag.String("approved-plan", "", "approved audit digest")
	extra := flag.Int("extra-warmup", 0, "additional approved trading sessions for suspensions")
	prepare := flag.Bool("prepare", false, "build an isolated candidate without activating")
	previous := flag.String("previous", "", "expected previous version or empty for first publication")
	activate := flag.String("activate", "", "isolated candidate to activate")
	rollback := flag.String("rollback", "", "isolated candidate to revert")
	report := flag.String("report", "", "reconcile version in isolated DB")
	flag.Parse()
	now := time.Now()
	if *ready && (!*daily || *to != "") {
		log.Fatal("-when-ready requires -daily without -to")
	}
	actions := 0
	for _, enabled := range []bool{*bundle != "", *history, *daily, *audit, *prepare, *fetch != "", *evidence != "", *activate != "", *rollback != "", *report != ""} {
		if enabled {
			actions++
		}
	}
	if actions > 1 || flag.NArg() != 0 {
		log.Fatal("select one action")
	}
	if *daily && *to == "" {
		*to = closeDate(now)
	}
	for _, d := range []string{*from, *to} {
		if _, e := time.Parse(time.DateOnly, d); e != nil {
			log.Fatal(e)
		}
	}
	dsn := os.Getenv("MARKET_BREADTH_DSN")
	if dsn == "" || *from > *to {
		log.Fatal("require MARKET_BREADTH_DSN and valid range")
	}
	db, e := sql.Open("postgres", dsn)
	if e != nil {
		log.Fatal(e)
	}
	defer db.Close()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if *bundle != "" {
		n, err := breadth.ImportBundle(ctx, db, os.Getenv("MARKET_BREADTH_DATABASE"), *to, *bundle)
		if err != nil {
			log.Fatal(err)
		}
		log.Print("verified offline days ", n)
		return
	}
	if *daily {
		ctx, cancel := context.WithTimeout(ctx, 45*time.Minute)
		defer cancel()
		if *ready {
			if e = scheduled(ctx, db, os.Getenv("MARKET_BREADTH_DATABASE"), *to, now); e != nil {
				log.Fatal(e)
			}
			return
		}
		if e = runDaily(ctx, db, os.Getenv("MARKET_BREADTH_DATABASE"), *to); e != nil {
			log.Fatal(e)
		}
		return
	}
	if *activate != "" || *rollback != "" {
		v := *activate
		if *rollback != "" {
			v = *rollback
		}
		if e = breadth.Switch(ctx, db, v, *previous, *rollback != ""); e != nil {
			log.Fatal(e)
		}
		return
	}
	if *report != "" {
		rows, e := breadth.Reconcile(ctx, db, *report)
		if e != nil {
			log.Fatal(e)
		}
		if e = json.NewEncoder(os.Stdout).Encode(rows); e != nil {
			log.Fatal(e)
		}
		return
	}
	if *history || *audit || *fetch != "" || *evidence != "" || *prepare {
		p, e := breadth.AuditWindow(ctx, db, *to, *points, *limit, *extra)
		if e != nil {
			log.Fatal(e)
		}
		if *audit {
			if e = json.NewEncoder(os.Stdout).Encode(p); e != nil {
				log.Fatal(e)
			}
			return
		}
		if *approved != p.Digest {
			log.Fatal("approved plan required or source changed")
		}
		if *prepare {
			v, e := breadth.Prepare(ctx, db, p, *expected, *previous)
			if e != nil {
				log.Fatal(e)
			}
			log.Print("candidate ", v)
			return
		}
		if *evidence != "" {
			var x breadth.Evidence
			readJSON(*evidence, &x)
			h, e := breadth.SaveEvidence(ctx, db, p, x, *expected)
			if e != nil {
				log.Fatal(e)
			}
			log.Print("verified evidence ", h)
			return
		}

		client, e := tushare.NewClient(strings.TrimSpace(os.Getenv("DAOSHARE_API_KEY")),
			tushare.WithEndpoint("https://teajoin.com"),
			tushare.WithHTTPClient(&http.Client{Timeout: 30 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}),
			tushare.WithRequestInterval(time.Second))
		if e != nil {
			log.Fatal(e)
		}
		if *history {
			n, err := breadth.ImportHistory(ctx, db, os.Getenv("MARKET_BREADTH_DATABASE"), p, *approved, client.Call)
			log.Print("verified historical days ", n)
			if err != nil {
				log.Fatal(err)
			}
			return
		}
		var gaps []breadth.Gap
		readJSON(*fetch, &gaps)
		n, e := breadth.Fetch(ctx, db, p, *approved, gaps, client.Call)
		if e != nil {
			log.Fatal(e)
		}
		log.Print("validated pages ", n)
		return
	}
	days, e := breadth.Coverage(ctx, db, *from, *to)
	if e != nil {
		log.Fatal(e)
	}
	if e = json.NewEncoder(os.Stdout).Encode(days); e != nil {
		log.Fatal(e)
	}
}

func readJSON(file string, v any) {
	data, e := os.ReadFile(file)
	if e != nil {
		log.Fatal(e)
	}
	if e = json.Unmarshal(data, v); e != nil {
		log.Fatal(e)
	}
}
