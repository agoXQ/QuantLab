package frozen

import (
	"context"
	"database/sql"
	j "github.com/agoXQ/QuantLab/app/backtest/domain/backtestjob"
	m "github.com/agoXQ/QuantLab/app/backtest/domain/marketdata"
	vo "github.com/agoXQ/QuantLab/app/backtest/domain/valueobject"
	"github.com/agoXQ/QuantLab/app/backtest/migrations"
	"github.com/agoXQ/QuantLab/pkg/replaydata"
	"github.com/google/uuid"
	_ "github.com/lib/pq"
	"os"
	"strings"
	"testing"
)

func TestFrozenMarket(t *testing.T) {
	if os.Getenv("QL_TEST_PG") == "" {
		t.Skip("set QL_TEST_PG")
	}
	c := context.Background()
	db, e := sql.Open("postgres", os.Getenv("QL_TEST_PG"))
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	exec := func(q string) {
		if _, e := db.Exec(q); e != nil {
			t.Fatal(e)
		}
	}
	schema := "frozen_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	exec("CREATE SCHEMA " + schema)
	defer exec("DROP SCHEMA " + schema + " CASCADE")
	exec("SET search_path TO " + schema)
	exec("CREATE TEMP TABLE market_bar(stock_code text,trade_date date,period text,data_version text, open_price numeric, high_price numeric, low_price numeric,close_price numeric,volume bigint,amount numeric); CREATE TEMP TABLE trading_calendar(trade_date date,is_open boolean); INSERT INTO trading_calendar VALUES('2025-01-02',true); INSERT INTO market_bar VALUES('000001','2025-01-02','day','v',10,10,10,10,200,2000)")
	exec(migrations.Schema())
	d, _ := vo.ParseDate("2025-01-02")
	job := &j.BacktestJob{UserID: 7, Universe: []string{"000001"}, DataVersion: "v", Range: vo.DateRange{Start: d, End: d}, Config: j.Config{Adjustment: "none", WarmupStart: "2025-01-02", CoverageDigest: "original"}}
	s := Store{db}
	capture := func(id string) {
		t.Helper()
		tx, e := db.Begin()
		if e != nil {
			t.Fatal(e)
		}
		defer tx.Rollback()
		if e = s.Capture(c, tx, tx, job, id); e != nil {
			t.Fatal(e)
		}
		if e = tx.Commit(); e != nil {
			t.Fatal(e)
		}
	}
	t.Setenv("QL_REPLAY_MAX_BYTES", "1")
	limited, e := db.Begin()
	if e != nil {
		t.Fatal(e)
	}
	err := s.Capture(c, limited, limited, job, "oversized")
	limited.Rollback()
	if err == nil || err.Error() != "REPLAY_CAPACITY_EXCEEDED" {
		t.Fatalf("oversized snapshot admitted: %v", err)
	}
	t.Setenv("QL_REPLAY_MAX_BYTES", "1000000")
	const day = "2025-01-02"
	revision := func(number int64) {
		job.Config.Sessions = &replaydata.Sessions{History: &replaydata.History{SHA: strings.Repeat(string(rune('a'+number)), 64)}, Opening: &replaydata.Opening{
			Revisions: map[string]int64{day: number}, Hits: map[string]map[string]int{"000001": {day: int(number)}},
		}, Delisting: map[string]string{"000001": "2025-01-04"}}
		job.Config.ReplayData = &replaydata.Snapshot{Version: "v", IndexEvidence: map[string]map[string]int64{"000300": {day: number}}, Factors: map[string]map[string]float64{"000001": {day: float64(number)}}}
		job.Config.Sample = &j.SampleSelection{Excluded: []string{"000002"}, Missing: 1, RequestedCount: 2}
	}
	revision(1)
	capture("A")
	a := *job
	revision(-1)
	job.Config.Sessions.Delisting["000001"] = "2025-01-03"
	exec("UPDATE market_bar SET open_price=11; UPDATE trading_calendar SET is_open=false")
	p, e := s.Open(c, &a)
	if e != nil {
		t.Fatal(e)
	}
	req := m.BarsRequest{StockCodes: a.Universe, Range: a.Range, DataVersion: "v"}
	for range 2 {
		bars, e := p.LoadBars(c, req)
		if e != nil || len(bars["000001"]) != 1 || bars["000001"][0].Open != 10 || bars["000001"][0].OpeningLimit != 1 || a.Config.ReplayData.IndexEvidence["000300"][day] != 1 || a.Config.ReplayData.Factors["000001"][day] != 1 || a.Config.Sessions.Delisting["000001"] != "2025-01-04" {
			t.Fatalf("read live bars: %v %v", bars, e)
		}
		bars["000001"][0].Open = 15
	}
	days, e := p.TradingDays(c, m.CalendarRequest{Range: a.Range})
	if e != nil || len(days) != 1 {
		t.Fatal(days, e)
	}
	// Gob omits zero fields. Decoding into reused storage must not
	// leak a previous stock's price or session flags.
	exec("UPDATE trading_calendar SET is_open=true; INSERT INTO market_bar VALUES('000002','2025-01-02','day','v',0,0,0,0,0,0)")
	job.Universe = []string{"000001", "000002"}
	capture("zero")
	mixed, e := s.Open(c, job)
	if e != nil {
		t.Fatal(e)
	}
	pair, e := mixed.LoadBars(c, m.BarsRequest{StockCodes: job.Universe, Range: a.Range, DataVersion: "v"})
	if e != nil || len(pair["000002"]) != 1 || pair["000002"][0].Open != 0 || pair["000002"][0].Volume != 0 || pair["000002"][0].OpeningLimit != 0 {
		t.Fatalf("cross-symbol residue: %v %v", pair, e)
	}
	job.Universe = a.Universe
	exec("DELETE FROM replay_ref WHERE subject_id='zero'")
	capture("B")
	fresh, e := s.Open(c, job)
	if e != nil {
		t.Fatal(e)
	}
	updated, e := fresh.LoadBars(c, req)
	if e != nil || len(updated["000001"]) != 1 || updated["000001"][0].OpeningLimit != -1 || updated["000001"][0].Open != 11 {
		t.Fatal("new revision", updated, e)
	}
	tampered := a
	tampered.Config.BuyRule = "C>10"
	if err := s.Verify(c, &tampered); err == nil || !strings.Contains(err.Error(), "INPUT_SNAPSHOT_CHANGED") {
		t.Fatal("rule tampering", err)
	}
	for _, sample := range []*j.SampleSelection{{Excluded: []string{"000003"}, Missing: 1, RequestedCount: 2}, {Excluded: []string{"000002"}, Missing: 2, RequestedCount: 2}} {
		forged := a
		forged.Config.Sample = sample
		if e := s.Verify(c, &forged); e == nil || !strings.Contains(e.Error(), "INPUT_SNAPSHOT_CHANGED") {
			t.Fatal("sample tampering", e)
		}
	}
	if a.Config.SnapshotID == job.Config.SnapshotID {
		t.Fatal("version reused after change")
	}
	if e = s.Verify(c, &a); e != nil {
		t.Fatal(e)
	}
	a.Config.CoverageDigest = "changed"
	if e = s.Verify(c, &a); e == nil || !strings.Contains(e.Error(), "INPUT_SNAPSHOT_CHANGED") {
		t.Fatal(e)
	}
	checkDiff := func(err error, field string) {
		t.Helper()
		x, ok := err.(interface {
			Difference() (string, string, string, string, string, int64)
		})
		if !ok {
			t.Fatalf("missing %s range: %v", field, err)
		}
		k, start, end, left, right, n := x.Difference()
		if k != field || start != "2025-01-02" || end != start || left == right || n != 1 {
			t.Fatal(k, start, end, left, right, n)
		}
	}
	checkDiff(e, "coverage_digest")
	a.Config.CoverageDigest = "original"
	capture("C")
	exec("INSERT INTO backtest_job(id,user_id,formula,universe,initial_capital,start_date,end_date,status) VALUES (1,7,'x','{}',100,current_date,current_date,'COMPLETED'),(2,7,'x','{}',100,current_date,current_date,'FAILED');UPDATE replay_ref SET kind='job',subject_id='1' WHERE subject_id='B';UPDATE replay_ref SET kind='job',subject_id='2' WHERE subject_id='C'")
	collect := func(want int) {
		t.Helper()
		if err := s.Collect(c); err != nil {
			t.Fatal(err)
		}
		var refs int
		if e := db.QueryRow("SELECT count(*) FROM replay_ref").Scan(&refs); e != nil || refs != want {
			t.Fatalf("refs=%d want=%d %v", refs, want, e)
		}
		if err := s.Verify(c, &a); err != nil {
			t.Fatal(err)
		}
	}
	collect(2)
	if err := s.Verify(c, job); err != nil {
		t.Fatal(err)
	}
	// Distinct proof, identical block. Keep it while an accepted command
	// still references the bytes even after the failed parent expires.
	job.Config.CoverageDigest = "different"
	capture("D")
	held := *job
	exec("UPDATE backtest_job SET finished_at=now()-interval '1 hour' WHERE id=2")
	collect(3)
	t.Setenv("QL_REPLAY_RETRY_TTL", "30m")
	collect(2)
	if err := (Store{DB: db}).Verify(c, &held); err != nil {
		t.Fatal(err)
	}
	exec("DELETE FROM replay_ref WHERE subject_id='D'")
	collect(1)
	collect(1)
	if err := s.Verify(c, job); err == nil {
		t.Fatal("unreferenced snapshot remains")
	}
	exec("UPDATE replay_block SET payload='bad'")
	if e = s.Verify(c, &a); e == nil || !strings.Contains(e.Error(), "INPUT_INTEGRITY_FAILED") {
		t.Fatal(e)
	}
	checkDiff(e, "market_block")
}
