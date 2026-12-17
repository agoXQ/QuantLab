package postgres

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/agoXQ/QuantLab/app/market/pb"
)

// Only a fresh isolated test database with no application data.
func coverageDB(t *testing.T) *sql.DB {
	t.Helper()
	dsn := os.Getenv("COVERAGE_SCAN_TEST_DSN")
	if dsn == "" {
		t.Skip("requires an empty isolated PostgreSQL test database")
	}
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	db.SetMaxOpenConns(1)
	execCoverage(t, db, `CREATE TEMP TABLE security(id bigint PRIMARY KEY,stock_code varchar(32) UNIQUE, listing_date date, delisting_date date);
 CREATE TEMP TABLE trading_calendar(trade_date date PRIMARY KEY,is_open bool);
 CREATE TEMP TABLE market_bar(stock_code varchar(32),trade_date date,period varchar(8),open_price numeric(20,6),high_price numeric(20,6),low_price numeric(20,6),close_price numeric(20,6), volume bigint,amount numeric(20,4),adj_factor numeric(20,6), data_version varchar(32), UNIQUE(stock_code,trade_date,period,data_version));
 CREATE INDEX ON market_bar(stock_code,trade_date DESC)`)
	return db
}

func execCoverage(t *testing.T, db *sql.DB, q string) {
	t.Helper()
	if _, err := db.ExecContext(t.Context(), q); err != nil {
		t.Fatal(err)
	}
}

func TestCoverageCodeSets(t *testing.T) {
	db := coverageDB(t)
	execCoverage(t, db, `INSERT INTO security SELECT s,lpad(s::text,6,'0'),'2024-01-01',NULL FROM generate_series(1,13) s;
 UPDATE security SET listing_date='2025-01-01' WHERE id=11;
 INSERT INTO trading_calendar SELECT '2024-01-01'::date+d,d<>1 FROM generate_series(0,4) d;
 INSERT INTO market_bar SELECT stock_code,trade_date,'day',1,1,1,1,CASE WHEN id=12 AND trade_date>'2024-01-01' THEN 0 ELSE 1 END,NULL,1,'v' FROM security CROSS JOIN trading_calendar WHERE id>=12;`)
	q := &pb.CoverageRequest{Start: "2024-01-03", End: "2024-01-05", Warmup: 1, DataVersion: "v"}
	for i := 14; i > 0; i-- {
		q.Codes = append(q.Codes, fmt.Sprintf("%06d", i))
	}
	got, err := CheckResearchCoverageWithDetails(t.Context(), db, q)
	if err != nil {
		t.Fatal(err)
	}
	if got.Missing != 44 || got.Unlisted != 4 || got.Suspended != 3 || len(got.Examples) != 8 {
		t.Fatal(got)
	}
	want := []string{"000001", "000002", "000003", "000004", "000005", "000006", "000007", "000008", "000009", "000010", "000014"}
	if !slices.Equal(got.MissingCodes, want) || !slices.Equal(got.TradableCodes, []string{"000013"}) {
		t.Fatalf("missing %v, tradable %v", got.MissingCodes, got.TradableCodes)
	}
	checkLegacy(t, db, q, got)
	tx, err := db.BeginTx(t.Context(), &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	long := &CoverageDetails{CoverageResult: &pb.CoverageResult{WarmupStart: got.WarmupStart}}
	if err := scanLongCoverage(t.Context(), tx, q, long); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(long.MissingCodes, got.MissingCodes) || !slices.Equal(long.TradableCodes, got.TradableCodes) || !slices.Equal(long.Examples, got.Examples) || long.Fingerprint != got.Fingerprint || long.Missing != got.Missing || long.Unlisted != got.Unlisted || long.Suspended != got.Suspended || long.OptionalMissing != got.OptionalMissing {
		t.Fatalf("long scan and short scan disagree: %+v vs %+v", long, got)
	}
}

var coverageOracle func(context.Context, *sql.DB, *pb.CoverageRequest) (*CoverageDetails, error)

func TestCoverageScanScale(t *testing.T) {
	if os.Getenv("COVERAGE_SCAN_SCALE") == "" {
		t.Skip("requires explicit opt-in")
	}
	db := coverageDB(t)
	q := &pb.CoverageRequest{Start: "2020-01-01", DataVersion: "v", Required: []string{"amount", "adjustment"}}
	for i := 1; i <= 5500; i++ {
		q.Codes = append(q.Codes, fmt.Sprintf("%06d", i))
	}
	execCoverage(t, db, `INSERT INTO security SELECT s,lpad(s::text,6,'0'),'2010-01-01',NULL FROM generate_series(1,5500) s`)
	start := 0
	for _, days := range []int{242, 1452} {
		q.End = time.Date(2020, 1, days, 0, 0, 0, 0, time.UTC).Format(time.DateOnly)
		execCoverage(t, db, fmt.Sprintf(`INSERT INTO trading_calendar SELECT '2020-01-01'::date+d,true FROM generate_series(%d,%d)d;
  INSERT INTO market_bar SELECT stock_code,trade_date,'day',10,12,8,10,1000,10000,1,'v' FROM security CROSS JOIN trading_calendar WHERE trade_date>='2020-01-01'::date+%d ORDER BY trade_date,stock_code;
  ANALYZE market_bar; ANALYZE trading_calendar;ANALYZE security;`, start, days-1, start))
		start = days
		var prev []byte
		for _, fn := range []struct {
			label string
			check func(context.Context, *sql.DB, *pb.CoverageRequest) (*CoverageDetails, error)
		}{{"candidate", CheckResearchCoverageWithDetails}, {"baseline", coverageOracle}} {
			if fn.check == nil {
				continue
			}
			begin := time.Now()
			got, err := fn.check(t.Context(), db, q)
			if err != nil || !got.Ready {
				t.Fatal(got, err)
			}
			t.Logf("%s days=%d elapsed=%s fingerprint=%s", fn.label, days, time.Since(begin), got.Fingerprint)
			blob, _ := json.Marshal(got)
			if prev != nil && string(prev) != string(blob) {
				t.Fatalf("legacy mismatch %s %s", prev, blob)
			}
			prev = blob
		}
		if os.Getenv("COVERAGE_SCAN_SCALE") == "1" {
			break
		}
	}
}

func checkLegacy(t *testing.T, db *sql.DB, q *pb.CoverageRequest, got *CoverageDetails) {
	t.Helper()
	if coverageOracle == nil {
		return
	}
	old, err := coverageOracle(t.Context(), db, q)
	if err != nil {
		t.Fatal(err)
	}
	a, _ := json.Marshal(old)
	b, _ := json.Marshal(got)
	if string(a) != string(b) {
		t.Fatalf("legacy mismatch %s %s", a, b)
	}
}

func TestCoverageCompatibility(t *testing.T) {
	db := coverageDB(t)
	execCoverage(t, db, `INSERT INTO security VALUES(1,'a,b',null,null),(2,'000002','2024-01-03','2024-01-06'),(3,'000003',null,null);
 INSERT INTO trading_calendar SELECT '2024-01-01'::date+d,d<>1 FROM generate_series(0,5)d;
 INSERT INTO market_bar SELECT stock_code,trade_date,'day',1,2,1,1,1,10,1,'v' FROM security CROSS JOIN trading_calendar;
 INSERT INTO market_bar SELECT 'other',trade_date,'day',1,2,1,1,1,10,1,'v' FROM trading_calendar;`)
	q := &pb.CoverageRequest{Start: "2024-01-03", End: "2024-01-06", Warmup: 1, DataVersion: "v", Codes: []string{"a,b", "000003", "000002", "000003"}}
	check := func() *CoverageDetails {
		got, err := CheckResearchCoverageWithDetails(t.Context(), db, q)
		if err != nil {
			t.Fatal(err)
		}
		checkLegacy(t, db, q, got)
		return got
	}
	before := check()
	if !before.Ready {
		t.Fatal(before)
	}
	execCoverage(t, db, `UPDATE market_bar SET close_price=1.000001 WHERE trade_date='2024-01-04' AND stock_code='a,b'`)
	if check().Fingerprint == before.Fingerprint {
		t.Fatal("missed price revision")
	}
	execCoverage(t, db, `UPDATE market_bar SET amount=NULL,volume=0 WHERE stock_code='000003';
 UPDATE market_bar SET adj_factor=NULL WHERE trade_date='2024-01-04';
 UPDATE market_bar SET open_price=0 WHERE trade_date='2024-01-01' AND stock_code='000002'`)
	check()
	q.Required = []string{"amount", "adjustment"}
	check()
	q.Codes = append(q.Codes, "other", "unknown")
	check()
	// Exercise the set-based query too, with sparse rows and duplicate codes.
	for i := 0; i < 1000; i++ {
		q.Codes = append(q.Codes, fmt.Sprintf("%06d", 100+i))
	}
	mixed := check()
	if len(mixed.MissingCodes) != 1005 || !slices.Equal(mixed.TradableCodes, []string{"000002", "a,b"}) {
		t.Fatalf("unexpected gap/tradable sets %d %v", len(mixed.MissingCodes), mixed.TradableCodes)
	}

	q.Warmup = 10
	check()
}
