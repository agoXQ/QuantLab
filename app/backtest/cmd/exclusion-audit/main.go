// Command exclusion-audit simulates the approved seed without writing flags.
// It opens read-only transactions and reports only aggregate counts.
package main

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"runtime/debug"
	"strings"
	"time"

	job "github.com/agoXQ/QuantLab/app/backtest/domain/backtestjob"
	"github.com/agoXQ/QuantLab/app/market/exclusionseed"
	market "github.com/agoXQ/QuantLab/app/market/infrastructure/postgres"
	pb "github.com/agoXQ/QuantLab/app/market/pb"
	"github.com/agoXQ/QuantLab/pkg/replaydata"
	"github.com/lib/pq"
)

func complete(c, b, p, d, e int, o *replaydata.Opening) bool {
	if c != b+p || p != d+e || e <= 0 || o == nil {
		return false
	}
	if o.Effective != nil {
		return o.Effective.Checked > 0 && o.Effective.Unknown == 0
	}
	return o.Checked > 0 && o.Unknown == 0
}

func check(db *sql.DB, start, end string, strict bool, flags map[string]bool) error {
	t := time.Now()
	ctx, cancel := context.WithTimeout(context.Background(), 260*time.Second)
	defer cancel()
	tx, err := db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var codes []string
	err = tx.QueryRowContext(ctx, `select array_agg(stock_code order by stock_code) from security where market='CN' and asset_type='STOCK' and status='LISTED' and current_setting('transaction_read_only')='on'`).Scan(pq.Array(&codes))
	if err != nil {
		return err
	}
	if len(codes) < 1000 {
		return fmt.Errorf("missing full market directory")
	}
	if !strict {
		ctx, codes, err = market.HistoricalPool(ctx, codes, start, end)
		if err != nil {
			return err
		}
	}
	j := &job.BacktestJob{Universe: codes}
	j.ApplyBacktestExclusions(flags)
	b := j.Config.BacktestExclusion
	q := &pb.CoverageRequest{Codes: j.Universe, Start: start, End: end, Warmup: 60, Required: []string{"price", "volume"}, DataVersion: "tushare-daily-raw-v1"}
	r, err := market.PreviewInView(ctx, db, tx, q, strict)
	if err != nil {
		return err
	}
	// Wide strict coverage deliberately stops before fetching limits on a daily gap.
	if strict && r.Reason == "PRICE_GAP" && r.Missing > 0 {
		fmt.Printf("start=%s end=%s strict=true candidates=%d flags=%d checked_pool=%d coverage=PRICE_GAP gaps=%d opening=not_evaluated elapsed=%s\n", start, end, len(codes), len(b.Excluded), len(j.Universe), r.Missing, time.Since(t))
		return nil
	}
	if r.SessionsProof == nil || r.SessionsProof.Opening == nil {
		return fmt.Errorf("%s missing opening proof (%s)", start, r.Reason)
	}
	o := r.SessionsProof.Opening
	n, u := o.Checked, o.Unknown
	removed := len(r.MissingCodes)
	if strict {
		removed = 0
	} else if o.Effective != nil {
		n, u = o.Effective.Checked, o.Effective.Unknown
	}
	used := len(j.Universe) - removed
	summary, _ := json.Marshal(b.Summary())
	fmt.Printf("start=%s end=%s strict=%t candidates=%d flags=%d checked_pool=%d daily_removed=%d remaining=%d coverage=%q gaps=%d verified=%d unknown=%d disclosure_bytes=%d elapsed=%s\n", start, end, strict, len(codes), len(b.Excluded), len(j.Universe), removed, used, r.Reason, r.Missing, n, u, len(summary), time.Since(t))
	if !strict && (!complete(len(codes), len(b.Excluded), len(j.Universe), removed, used, o) || (!r.Ready && r.Reason != "PRICE_GAP") || len(r.TradableCodes) == 0) {
		return fmt.Errorf("incomplete research evidence")
	}
	return nil
}

func main() {
	raw := exclusionseed.TSV()
	if fmt.Sprintf("%x", sha256.Sum256([]byte(raw))) != exclusionseed.Digest {
		log.Fatal("seed checksum")
	}
	flags := map[string]bool{}
	for _, line := range strings.Split(strings.TrimSpace(raw), "\n")[1:] {
		flags[line[:6]] = true
	}
	if len(flags) != 260 || os.Getenv("QL_AUDIT_DSN") == "" || os.Getenv("QL_HISTORY_SHA") == "" || os.Getenv("QL_RETIRED_SHA") == "" {
		log.Fatal("requires verified directory and history settings")
	}
	db, err := sql.Open("postgres", os.Getenv("QL_AUDIT_DSN"))
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()
	modes := []bool{false, true}
	if len(os.Args) == 2 && os.Args[1] == "strict" {
		modes = []bool{true}
	} else if len(os.Args) != 1 {
		log.Fatal("usage: exclusion-audit [strict]")
	}
	for _, strict := range modes {
		for _, w := range [][2]string{{"2021", "2022"}, {"2023", "2024"}, {"2025", "2025"}, {"2026", "2026"}} {
			if err := check(db, w[0]+"-01-01", w[1]+"-12-31", strict, flags); err != nil {
				log.Fatal(err)
			}
			debug.FreeOSMemory()
		}
	}
}
