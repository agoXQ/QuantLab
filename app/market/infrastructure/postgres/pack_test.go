package postgres

import (
	"database/sql"
	"fmt"
	"github.com/agoXQ/QuantLab/app/market/pb"
	"os"
	"testing"
	"time"
)

func TestPackProof(t *testing.T) {
	dsn := os.Getenv("PACK_TEST_DSN")
	if dsn == "" {
		t.Skip()
	}
	db, e := sql.Open("postgres", dsn)
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	execCoverage(t, db, "CREATE TEMP TABLE security(id int,stock_code text,listing_date date,delisting_date date);INSERT INTO security SELECT i,lpad(i::text,6,'0'),null,null FROM generate_series(1,1200)i")
	q := &pb.CoverageRequest{Start: "2020-01-01", End: "2025-12-31", Required: []string{"amount"}, DataVersion: "tushare-daily-raw-v1"}
	for i := 1; i <= 1200; i++ {
		q.Codes = append(q.Codes, fmt.Sprintf("%06d", i))
	}
	var dates []string
	for d := 0; d < 242; d++ {
		dates = append(dates, time.Date(2020, 1, 1+d, 0, 0, 0, 0, time.UTC).Format(time.DateOnly))
	}
	tx, e := db.Begin()
	if e != nil {
		t.Fatal(e)
	}
	defer tx.Rollback()
	if !historyPack(t.Context(), tx, q, "2019-10-09") {
		t.Fatal("pack unavailable")
	}
	var fp string
	for _, preview := range []bool{false, true} {
		x := &CoverageDetails{CoverageResult: &pb.CoverageResult{WarmupStart: "2019-10-09"}}
		now := time.Now()
		if e := scanCoverage(t.Context(), tx, q, x, dates, dates, nil, preview); e != nil {
			t.Fatal(e)
		}
		t.Log(preview, time.Since(now))
		if x.Fingerprint == "" || x.Missing != 0 || preview && fp != x.Fingerprint {
			t.Fatal(x.Fingerprint, x.Missing)
		}
		fp = x.Fingerprint
	}
	if _, e = tx.Exec("delete from market_bar where stock_code='000001'"); e != nil || historyPack(t.Context(), tx, q, "2019-10-09") {
		t.Fatal("stale pack", e)
	}
}
