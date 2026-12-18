package postgres

import (
	"database/sql"
	"github.com/agoXQ/QuantLab/app/market/pb"
	"os"
	"testing"
)

func TestDurablePreview(t *testing.T) {
	d := os.Getenv("REPLAY_TEST_DSN")
	if d == "" {
		t.Skip()
	}
	db, e := sql.Open("postgres", d)
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	ctx := t.Context()
	q := &pb.CoverageRequest{DataVersion: "tushare-daily-raw-v1", Codes: []string{"600000"}}
	exec := func(cmd string) {
		if _, e := db.Exec(cmd); e != nil {
			t.Fatal(e)
		}
	}
	exec("alter table market_ingest.daily_revision add column visible_at timestamptz,add column source text,add column dataset text")
	read := func() (cacheToken, *CoverageDetails) {
		tx, e := db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
		if e != nil {
			t.Fatal(e)
		}
		defer tx.Rollback()
		return loadPreview(ctx, tx, q, false)
	}
	k, _ := read()
	k.save(ctx, db, &CoverageDetails{CoverageResult: &pb.CoverageResult{Fingerprint: "abc"}, MissingCodes: []string{"X"}})
	exec("create table unrelated(i int);insert into unrelated values(2)")
	_, x := read()
	if x == nil || x.Fingerprint != "abc" || x.MissingCodes[0] != "X" {
		t.Fatal("unrelated change evicted proof")
	}
	exec("insert into market_bar values(3)")
	if _, x = read(); x != nil {
		t.Fatal("stale result")
	}
}
