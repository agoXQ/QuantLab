package frozen

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	j "github.com/agoXQ/QuantLab/app/backtest/domain/backtestjob"
	vo "github.com/agoXQ/QuantLab/app/backtest/domain/valueobject"
	"github.com/agoXQ/QuantLab/app/backtest/migrations"
	market "github.com/agoXQ/QuantLab/app/market/infrastructure/postgres"
	mp "github.com/agoXQ/QuantLab/app/market/pb"
	"github.com/agoXQ/QuantLab/pkg/replaydata"
	"github.com/agoXQ/QuantLab/pkg/replaymetrics"
	"github.com/google/uuid"
)

func testView(t *testing.T) (*sql.DB, *sql.Tx) {
	t.Helper()
	dsn := os.Getenv("COVERAGE_SCAN_TEST_DSN")
	if dsn == "" {
		t.Skip("requires an empty isolated PostgreSQL test database")
	}
	db, e := sql.Open("postgres", dsn)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { db.Close() })
	db.SetMaxOpenConns(1)
	tx, e := db.BeginTx(t.Context(), &sql.TxOptions{Isolation: sql.LevelRepeatableRead})
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { tx.Rollback() })
	execFixture(t, tx, `CREATE TEMP TABLE security(id bigint,stock_code text UNIQUE,listing_date date,delisting_date date,exchange text);
 CREATE TEMP TABLE trading_calendar(trade_date date PRIMARY KEY,is_open bool);
 CREATE TEMP TABLE daily_source(stock_code text,trade_date date,period text,open_price numeric(20,6), high_price numeric(20,6),low_price numeric(20,6),close_price numeric(20,6),volume bigint,amount numeric(20,4),adj_factor numeric(20,6),data_version text);
 CREATE TEMP SEQUENCE day_reads;
 CREATE TEMP VIEW market_bar AS SELECT * FROM daily_source WHERE nextval('day_reads')>0`)
	return db, tx
}

func execFixture(t *testing.T, tx *sql.Tx, sql string) {
	t.Helper()
	if _, e := tx.ExecContext(t.Context(), sql); e != nil {
		t.Fatal(e)
	}
}

func assertReads(t *testing.T, tx *sql.Tx, n int) {
	t.Helper()
	var seen int
	if err := tx.QueryRow("SELECT last_value FROM day_reads").Scan(&seen); err != nil {
		t.Fatal(err)
	}
	if seen != n {
		t.Fatalf("raw day reads = %d, want %d", seen, n)
	}
}

func TestPreparedOpening(t *testing.T) {
	db, tx := testView(t)
	execFixture(t, tx, `CREATE SCHEMA market_ingest;
 CREATE TABLE market_ingest.daily_revision(id bigint, trade_date date, source text,dataset text,visible_at timestamptz,withdrawn bool);
 CREATE TABLE market_ingest.daily_revision_row(revision_id bigint,object_code text,payload jsonb);
 INSERT INTO security SELECT i,lpad(i::text,6,'0'),CASE WHEN i>1 THEN '2026-01-01'::date END,null,'SZSE' FROM generate_series(1,1000)i;
 INSERT INTO trading_calendar SELECT '2025-01-01'::date+i,true FROM generate_series(0,3)i;
 INSERT INTO daily_source SELECT '000001',trade_date,'day',10.000001,11,8,10,3,null,1,'tushare-daily-raw-v1' FROM trading_calendar;
 INSERT INTO market_ingest.daily_revision SELECT extract(day from trade_date),trade_date,'daoshare','stk_limit','2024-01-01',false FROM trading_calendar;
 INSERT INTO market_ingest.daily_revision_row SELECT id,'000001.SZ',jsonb_build_object('ts_code','000001.SZ','trade_date',to_char(trade_date,'YYYYMMDD'),'up_limit',10.000001,'down_limit',9)
 FROM market_ingest.daily_revision WHERE id<=3;
 INSERT INTO market_ingest.daily_revision_row SELECT * FROM market_ingest.daily_revision_row WHERE revision_id=2;
 INSERT INTO market_ingest.daily_revision VALUES(9,'2025-01-03','daoshare','stk_limit','2024-01-02',true);`)
	q := &mp.CoverageRequest{Start: "2025-01-01", End: "2025-01-04", DataVersion: "tushare-daily-raw-v1"}
	for _, n := range []int{1, 1000} {
		for len(q.Codes) < n {
			q.Codes = append(q.Codes, fmt.Sprintf("%06d", len(q.Codes)+1))
		}
		for _, mode := range []string{"strict", "research"} {
			t.Run(fmt.Sprintf("%s/%d", mode, n), func(t *testing.T) {
				strict := mode == "strict"
				ctx := t.Context()
				reference := ctx
				// The direct reader defaults to the latest venue rules. New
				// strict jobs still use the pre-rollout version.
				if strict {
					reference = market.WithFrozenVenues(ctx, nil)
				}
				want, e := market.PreviewInView(reference, db, tx, q, strict)
				if e != nil {
					t.Fatal(e)
				}
				if !want.Ready || want.SessionsProof.Opening.Up != 1 || want.SessionsProof.Opening.Unknown != 3 {
					t.Fatalf("bad limit fixture: %+v", want.SessionsProof.Opening)
				}
				execFixture(t, tx, "ALTER SEQUENCE day_reads RESTART WITH 1")
				p, e := Prepare(ctx, db, tx, q, strict)
				if e != nil {
					t.Fatal(e)
				}
				defer p.Close()
				if got := p.Coverage.SessionsProof.VenueVersion; (got == 0) != strict || got != want.SessionsProof.VenueVersion {
					t.Fatalf("venue version: prepared=%d reference=%d", got, want.SessionsProof.VenueVersion)
				}
				if !reflect.DeepEqual(p.Coverage, want) {
					t.Fatalf("opening changed: %+v vs %+v", p.Coverage.SessionsProof.Opening, want.SessionsProof.Opening)
				}
				assertReads(t, tx, 4)
			})
		}
	}
}

func TestDaySpoolChecksAndCleanup(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("TMPDIR", dir)
	newSpool := func() *daySpool {
		s, e := newDaySpool([]string{"A"}, "2000-02-02")
		if e != nil {
			t.Fatal(e)
		}
		t.Cleanup(func() { s.file.Close() })
		if e = s.BeginDays("2000-01-01"); e != nil {
			t.Fatal(e)
		}
		s.pageSize = 32
		for i := range 33 {
			if e = s.StoreDay("A", i, "1.1,3,1,3,2,,1"); e != nil {
				t.Fatal(e)
			}
		}
		if e = s.finish(); e != nil {
			t.Fatal(e)
		}
		return s
	}
	s := newSpool()
	if files, e := os.ReadDir(dir); e != nil || len(files) > 0 {
		t.Fatalf("named spool %v %v", files, e)
	}
	seen := map[int64]int{}
	e := s.OpeningPrices(t.Context(), func(codes []string, days []int64, prices []string) error {
		for i, d := range days {
			if codes[i] != "A" || prices[i] != "1.1" {
				t.Fatal(codes, prices)
			}
			seen[d]++
		}
		return nil
	})
	if e != nil || len(seen) != 33 {
		t.Fatal(seen, e)
	}
	for _, v := range seen {
		if v != 1 {
			t.Fatal("repeated day")
		}
	}
	read := func(s *daySpool) error { return s.read(t.Context(), 1, func(string, int, string) error { return nil }) }
	last := s.buckets[1].head - 1
	var check [1]byte
	if _, e = s.file.ReadAt(check[:], last); e != nil {
		t.Fatal(e)
	}
	check[0] ^= 1
	if _, e = s.file.WriteAt(check[:], last); e != nil {
		t.Fatal(e)
	}
	if read(s) == nil {
		t.Fatal("digest mismatch accepted")
	}
	s = newSpool()
	if e = s.file.Truncate(0); e != nil {
		t.Fatal(e)
	}
	if read(s) == nil {
		t.Fatal("short read accepted")
	}
	s = newSpool()
	s.file.Close()
	if e = s.StoreDay("A", 30, "1,2,3,4,5,6,7"); e != nil {
		t.Fatal(e)
	}
	if s.finish() == nil {
		t.Fatal("write failure ignored")
	}
}

func prepareSchema(t *testing.T, tx *sql.Tx) {
	t.Helper()
	schema := "prepared_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	execFixture(t, tx, "CREATE SCHEMA "+schema+"; SET LOCAL search_path TO "+schema)
	execFixture(t, tx, migrations.Schema())
}

func setupPrepared(t *testing.T) (*sql.DB, *sql.Tx, *mp.CoverageRequest, *j.BacktestJob) {
	t.Helper()
	db, tx := testView(t)
	prepareSchema(t, tx)
	execFixture(t, tx, `INSERT INTO security VALUES(1,'A',null,null,'SZSE'),(2,'B',null,null,'SZSE');
 INSERT INTO trading_calendar SELECT '2025-01-01'::date+i,i<>10 FROM generate_series(0,62)i;
 INSERT INTO daily_source SELECT 'A',trade_date,'day',10.000001,11,8,10.25,9007199254740993,null,1,'v' FROM trading_calendar ORDER BY trade_date DESC;
 INSERT INTO daily_source VALUES('B','2025-01-02','day',null,4,1,2,5,9,1,'v')`)
	q := &mp.CoverageRequest{Codes: []string{"A", "B"}, Start: "2025-01-02", End: "2025-03-04", Warmup: 1, DataVersion: "v"}
	start, _ := time.Parse(time.DateOnly, q.Start)
	end, _ := time.Parse(time.DateOnly, q.End)
	job := &j.BacktestJob{UserID: 15, Universe: []string{"A"}, Range: vo.DateRange{Start: start, End: end}, DataVersion: "v", Config: j.Config{LookbackBars: 1, ResearchIndex: true, Adjustment: "none", Sample: &j.SampleSelection{Excluded: []string{"B"}, RequestedCount: 2}}}
	return db, tx, q, job
}

func TestPreparedSourceReplay(t *testing.T) {
	db, tx, q, job := setupPrepared(t)
	ctx, metrics := replaymetrics.Observe(t.Context())
	p, e := Prepare(ctx, db, tx, q, false)
	if e != nil {
		t.Fatal(e)
	}
	defer p.Close()
	job.Config.CoverageDigest = p.Coverage.Fingerprint
	job.Config.WarmupStart = p.Coverage.WarmupStart
	job.Config.Sessions = p.Coverage.SessionsProof
	if err := p.Build(ctx, job); err != nil {
		t.Fatal(err)
	}
	if err := p.Publish(ctx, tx, job, "prepared"); err != nil {
		t.Fatal(err)
	}
	assertReads(t, tx, 64)
	if v := metrics.Snapshot(); v["source_rows"] != 64 || v["source_scans"] != 1 || v["blocks"] != 3 || v["compressions"] != 3 || v["spool_bytes"] == 0 {
		t.Fatal(v)
	}
	if job.Config.SnapshotFormat != 2 || job.Config.SnapshotID == "" {
		t.Fatal(job.Config.SnapshotID)
	}
	legacy := *job
	if err := (Store{DB: db}).Capture(t.Context(), tx, tx, &legacy, "oracle"); err != nil {
		t.Fatal(err)
	}
	if job.Config.SnapshotID != legacy.Config.SnapshotID {
		t.Fatalf("manifest or block mismatch %s vs %s", job.Config.SnapshotID, legacy.Config.SnapshotID)
	}
}

func TestPreparedGroupPublication(t *testing.T) {
	db, tx, q, job := setupPrepared(t)
	ctx, metrics := replaymetrics.Observe(t.Context())
	p, e := Prepare(ctx, db, tx, q, false)
	if e != nil {
		t.Fatal(e)
	}
	defer p.Close()
	job.Config.CoverageDigest = p.Coverage.Fingerprint
	job.Config.WarmupStart = p.Coverage.WarmupStart
	job.Config.Sessions = p.Coverage.SessionsProof
	if err := p.Build(ctx, job); err != nil {
		t.Fatal(err)
	}
	execFixture(t, tx, "UPDATE daily_source SET open_price=42; SAVEPOINT first_slot")
	if err := p.Publish(ctx, tx, job, "first"); err != nil {
		t.Fatalf("publish reread source: %v", err)
	}
	assertReads(t, tx, 64)
	execFixture(t, tx, "ROLLBACK TO SAVEPOINT first_slot")
	t.Setenv("QL_REPLAY_MAX_BYTES", "1")
	if err := p.Publish(ctx, tx, job, "tiny"); err == nil || err.Error() != "REPLAY_CAPACITY_EXCEEDED" {
		t.Fatalf("capacity: %v", err)
	}
	execFixture(t, tx, "ROLLBACK TO SAVEPOINT first_slot")
	t.Setenv("QL_REPLAY_MAX_BYTES", "10000000")
	keys := map[string]bool{}
	for i := range 5 {
		x := *job
		x.Config.DependencyDigest = fmt.Sprint("rule", i)
		if err := p.Publish(ctx, tx, &x, fmt.Sprint(i)); err != nil {
			t.Fatal(err)
		}
		keys[x.Config.SnapshotID] = true
	}
	var blocks, refs, manifests int
	if e = tx.QueryRow("SELECT (SELECT count(*) FROM replay_block),(SELECT count(*) FROM replay_ref),(SELECT count(*) FROM replay_manifest)").Scan(&blocks, &refs, &manifests); e != nil {
		t.Fatal(e)
	}
	if blocks != 3 || refs != 5 || manifests != 5 || len(keys) != 5 {
		t.Fatal(blocks, refs, manifests, keys)
	}
	if v := metrics.Snapshot(); v["source_scans"] != 1 || v["compressions"] != 3 || v["block_reads"] < 15 {
		t.Fatal(v)
	}
	changedJob := *job
	changedJob.UserID++
	if e = p.Publish(ctx, tx, &changedJob, "foreign"); e != changed {
		t.Fatalf("incompatible inputs shared: %v", e)
	}
	execFixture(t, tx, "UPDATE replay_block SET payload=decode('abcd','hex')")
	if e = p.Publish(ctx, tx, job, "corrupt"); e != corrupt {
		t.Fatalf("existing payload not verified: %v", e)
	}
}

func TestPreparedRejectsChangedSelection(t *testing.T) {
	db, tx, q, job := setupPrepared(t)
	for _, tc := range []struct {
		name   string
		change func(*j.BacktestJob)
	}{
		{"sample", func(v *j.BacktestJob) { v.Config.Sample.Excluded = []string{"UNKNOWN"} }},
		{"proof", func(v *j.BacktestJob) {
			v.Config.Sessions = &replaydata.Sessions{Listing: map[string]string{"A": "2025-01-03"}}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p, e := Prepare(t.Context(), db, tx, q, false)
			if e != nil {
				t.Fatal(e)
			}
			defer p.Close()
			x := *job
			sample := *job.Config.Sample
			x.Config.Sample = &sample
			x.Config.CoverageDigest = p.Coverage.Fingerprint
			x.Config.WarmupStart = p.Coverage.WarmupStart
			x.Config.Sessions = p.Coverage.SessionsProof
			tc.change(&x)
			if e = p.Build(t.Context(), &x); e != changed {
				t.Fatalf("accepted changed %s: %v", tc.name, e)
			}
			if e = p.Publish(t.Context(), tx, &x, "invalid"); e != missing {
				t.Fatalf("partial build published: %v", e)
			}
		})
	}
}

func TestPreparedRejectsDamagedOutput(t *testing.T) {
	db, tx, q, job := setupPrepared(t)
	p, e := Prepare(t.Context(), db, tx, q, false)
	if e != nil {
		t.Fatal(e)
	}
	defer p.Close()
	job.Config.CoverageDigest = p.Coverage.Fingerprint
	job.Config.WarmupStart = p.Coverage.WarmupStart
	job.Config.Sessions = p.Coverage.SessionsProof
	if e = p.Build(t.Context(), job); e != nil {
		t.Fatal(e)
	}
	if p.raw != nil || p.view != nil {
		t.Fatal("build held raw input or source view")
	}
	if e = p.payloads.Truncate(1); e != nil {
		t.Fatal(e)
	}
	if e = p.Publish(t.Context(), tx, job, "truncated"); e == nil {
		t.Fatal("truncated block published")
	}
	var n int
	if e = tx.QueryRow("SELECT count(*) FROM replay_ref").Scan(&n); e != nil || n != 0 {
		t.Fatal(n, e)
	}
	p.Close()
	if e = p.Publish(t.Context(), tx, job, "closed"); e != missing {
		t.Fatalf("closed preparation reused: %v", e)
	}
}

func TestPreparedSupplementAndCancellation(t *testing.T) {
	db, tx := testView(t)
	prepareSchema(t, tx)
	execFixture(t, tx, `CREATE SCHEMA market_ingest;
 CREATE TABLE market_ingest.daily_revision(id bigint, trade_date date, source text,dataset text,visible_at timestamptz,withdrawn bool);
 CREATE TABLE market_ingest.daily_revision_row(revision_id bigint,object_code text,payload jsonb);
 CREATE SCHEMA bao_history_v1;
 CREATE TABLE bao_history_v1.listings(symbol text,ipo date);
 CREATE TABLE bao_history_v1.latest(symbol text,trade_date date,id bigint,bar jsonb,evidence jsonb,is_index bool,verdict text,gap bool,trading bool);
 INSERT INTO security VALUES(1,'000001',null,null,'SZSE');
 INSERT INTO trading_calendar VALUES('2025-01-01',true),('2025-01-02',true),('2025-01-03',true);
 INSERT INTO daily_source SELECT '000001',trade_date,'day',10,11,8,10,3,null,1,'tushare-daily-raw-v1' FROM trading_calendar WHERE trade_date<>'2025-01-02';
 INSERT INTO market_ingest.daily_revision VALUES(17,'2025-01-02','daoshare','suspend_d','2024-01-01',false);
 INSERT INTO bao_history_v1.latest VALUES('sz.000001','2025-01-02',9,'[10,10,10,10]',
 '{"source":"baostock","adjustflag":"3","reference":{"suspend_d":{"suspend_type":"S"},"revision_ids":{"suspend_d":17}},"previous_close":10}',false,'HALT_MATCH',true,false);`)
	q := &mp.CoverageRequest{Codes: []string{"000001"}, Start: "2025-01-01", End: "2025-01-03", DataVersion: "tushare-daily-raw-v1"}
	ctx, stats := replaymetrics.Observe(t.Context())
	p, e := Prepare(ctx, db, tx, q, true)
	if e != nil {
		t.Fatal(e)
	}
	defer p.Close()
	if !p.Coverage.Ready || p.Coverage.SessionsProof.Count() != 1 || p.Coverage.Suspended != 1 {
		t.Fatal(p.Coverage)
	}
	start, _ := vo.ParseDate(q.Start)
	end, _ := vo.ParseDate(q.End)
	job := &j.BacktestJob{UserID: 5, Universe: q.Codes, Range: vo.DateRange{Start: start, End: end}, DataVersion: q.DataVersion, Config: j.Config{Adjustment: "none", WarmupStart: q.Start, Sessions: p.Coverage.SessionsProof, CoverageDigest: p.Coverage.Fingerprint}}
	if e = p.Build(ctx, job); e != nil {
		t.Fatal(e)
	}
	if e = p.Publish(ctx, tx, job, "prepared"); e != nil {
		t.Fatal(e)
	}
	key := job.Config.SnapshotID
	if e = (Store{DB: db}).Capture(t.Context(), tx, tx, job, "oracle"); e != nil {
		t.Fatal(e)
	}
	if job.Config.SnapshotID != key {
		t.Fatal("halt applied twice or omitted")
	}
	cancelled, e := Prepare(ctx, db, tx, q, true)
	if e != nil {
		t.Fatal(e)
	}
	defer cancelled.Close()
	c, stop := context.WithCancel(ctx)
	stop()
	if e = cancelled.Build(c, job); !errors.Is(e, context.Canceled) || cancelled.raw != nil {
		t.Fatalf("cancellation did not release source: %v", e)
	}
	if e = cancelled.Publish(ctx, tx, job, "partial"); e != missing {
		t.Fatalf("cancelled input reused: %v", e)
	}
	if values := stats.Snapshot(); values["source_scans"] != 2 || values["source_rows"] != 4 || values["supplement_queries"] < 6 {
		t.Fatalf("supplements not separately accounted: %v", values)
	}
}
