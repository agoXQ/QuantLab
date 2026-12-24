package main

import (
	"bytes"
	"context"
	"database/sql"
	"fmt"
	"github.com/agoXQ/QuantLab/app/market/infrastructure/postgres/market_ingest"
	"log"
	"os"
	"strings"
	"time"
)

// Compare exact response bytes including version. The new path must hit,
// while the reference gets a separate, longer read-only diagnostic budget.
func verify(ctx context.Context, db *sql.DB, arg string) error {
	parts := strings.Split(arg, ",")
	if len(parts) != 3 {
		return fmt.Errorf("expected symbol,start,end")
	}
	d := marketingest.Dashboard{DB: db}
	var first []byte
	for _, mode := range []string{"verify", "0"} {
		if err := os.Setenv("CHART_MONTH_READ", mode); err != nil {
			return err
		}
		budget := 2 * time.Second
		if mode == "0" {
			budget = 45 * time.Second
		}
		c, stop := context.WithTimeout(ctx, budget)
		start := time.Now()
		data, err := d.ChartContext(c, parts[0], parts[1], parts[2], "", "", "board,valuation,chips,flow,margin")
		stop()
		if err != nil {
			return err
		}
		log.Printf("symbol=%s monthly=%s elapsed=%v bytes=%d", parts[0], mode, time.Since(start), len(data))
		if mode == "verify" {
			first = data
		} else if !bytes.Equal(first, data) {
			return fmt.Errorf("different response or revision")
		}
	}
	return nil
}
