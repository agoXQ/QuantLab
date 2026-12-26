package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/agoXQ/QuantLab/app/market/domain/marketbar"
	"github.com/agoXQ/QuantLab/app/market/domain/valueobject"
	"github.com/agoXQ/QuantLab/pkg/replaymetrics"
)

func TestDailyWindowQuery(t *testing.T) {
	db := coverageDB(t)
	execCoverage(t, db, `INSERT INTO market_bar(stock_code,trade_date,period,close_price,volume,data_version)
 VALUES ('A','2024-02-28','day',1.151234,20,'v'), ('A','2024-03-01','day',3,30,'v'),
 ('A','2024-02-29','day',2,25,'v'),('A','2024-03-01','day',4,40,'old'),
 ('A','2024-02-28','week',5,50,'v'),('C','2024-02-29','day',NULL,NULL,'v')`)
	repo := NewMarketBarRepository(db)
	start := time.Date(2024, 2, 28, 0, 0, 0, 0, time.UTC)
	end := start.AddDate(0, 0, 2)
	base := marketbar.BatchRangeQuery{StockCodes: []string{" a ", "A", "b", "C"}, Period: valueobject.PeriodDay,
		Range: valueobject.DateRange{Start: start, End: end}, DataVersion: "v", Limit: 3}
	query := repo.RangeDailyWindow
	check := func(name string, q marketbar.BatchRangeQuery, branch string) {
		t.Helper()
		t.Run(name, func(t *testing.T) {
			ctx, metrics := replaymetrics.Observe(t.Context())
			want, err := repo.RangeBatch(ctx, q)
			if err != nil {
				t.Fatal(err)
			}
			if m := metrics.Snapshot(); m["direct_queries"] != 0 {
				t.Fatal("general RangeBatch must not opt in", m)
			}
			got, err := query(ctx, q)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, want) || got["B"] != nil {
				t.Fatalf("window mismatch: got %+v want %+v", got, want)
			}
			if name == "over-limit" && (len(got["A"]) != 2 || got["A"][0].Close != 2 || got["A"][1].Close != 3) {
				t.Fatalf("per-stock tail lost: %+v", got["A"])
			}
			if name == "leap-day-limit" && (len(got["A"]) != 3 || got["A"][0].Close != 1.151234 || got["A"][0].Volume != 20 || got["C"][0].Close != 0 || got["C"][0].Volume != 0) {
				t.Fatalf("daily projection changed: %+v", got)
			}
			m := metrics.Snapshot()
			if m[branch] != 1 || m["direct_queries"]+m["ranked_queries"]+m["empty_queries"] != 1 {
				t.Fatalf("want %s=1, got %v", branch, m)
			}
			plain, err := query(t.Context(), q)
			if err != nil || !reflect.DeepEqual(plain, want) {
				t.Fatalf("without metrics: %v, %v", plain, err)
			}
		})
	}
	check("leap-day-limit", base, "direct_queries")
	q := base
	q.Limit++
	check("under-limit", q, "direct_queries")
	q.Limit -= 2
	check("over-limit", q, "ranked_queries")
	q = base
	q.Limit = 0
	check("implicit-limit", q, "ranked_queries")
	q = base
	q.Period = valueobject.PeriodWeek
	check("non-day", q, "ranked_queries")
	q.Period = ""
	check("implicit-period", q, "ranked_queries")
	q = base
	q.DataVersion = ""
	q.Limit = 10
	check("all-versions", q, "ranked_queries")
	q = base
	q.Range.Start = time.Time{}
	check("open-start", q, "ranked_queries")
	q = base
	q.Range.End = time.Time{}
	check("open-end", q, "ranked_queries")
	q = base
	q.Range.Start = start.Add(time.Hour)
	check("non-midnight", q, "ranked_queries")
	q = base
	q.Range.End = time.Date(2024, 3, 1, 0, 0, 0, 0, time.FixedZone("other", 28800))
	check("ambiguous-zone", q, "ranked_queries")
	q = base
	q.StockCodes = []string{"B"}
	check("missing", q, "empty_queries")
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := query(ctx, base); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancellation lost: %v", err)
	}

	// Reuse the repository while the database relation changes. An index name
	// or a cached result from a prior call is not evidence of uniqueness.
	execCoverage(t, db, `ALTER TABLE market_bar RENAME TO daily_rows;
 CREATE TEMP VIEW market_bar AS SELECT * FROM daily_rows`)
	check("view", base, "ranked_queries")
	execCoverage(t, db, `DROP VIEW market_bar;
 CREATE TEMP TABLE market_bar AS SELECT * FROM daily_rows;
 CREATE UNIQUE INDEX uq_market_bar ON market_bar(stock_code,trade_date,period,data_version) WHERE period='day'`)
	check("partial-index", base, "ranked_queries")
	execCoverage(t, db, `DROP INDEX uq_market_bar;
 CREATE UNIQUE INDEX uq_market_bar ON market_bar(stock_code,trade_date,period,lower(data_version))`)
	check("expression-index", base, "ranked_queries")
	execCoverage(t, db, `DROP INDEX uq_market_bar;
 ALTER TABLE market_bar ADD CONSTRAINT uq_market_bar UNIQUE (stock_code,trade_date,period,data_version) DEFERRABLE`)
	check("deferrable", base, "ranked_queries")
	execCoverage(t, db, `ALTER TABLE market_bar DROP CONSTRAINT uq_market_bar;
 INSERT INTO market_bar(stock_code,trade_date,period,close_price,data_version) VALUES ('A','2024-02-28','day',1.151234,'v')`)
	check("duplicates", base, "ranked_queries")
	execCoverage(t, db, `DELETE FROM market_bar WHERE data_version='old' OR (stock_code='A' AND volume IS NULL);
 CREATE UNIQUE INDEX uq_market_bar ON market_bar(stock_code,trade_date,period)`)
	check("stronger-key", base, "direct_queries")
	execCoverage(t, db, `CREATE TEMP TABLE child_daily() INHERITS (market_bar)`)
	check("inherited", base, "ranked_queries")
	execCoverage(t, db, `DROP TABLE child_daily;
 ALTER TABLE market_bar ALTER COLUMN trade_date TYPE TIMESTAMP`)
	check("timestamp", base, "ranked_queries")
}

// The catalog predicate and the chosen branch must share a statement.
// If either branch runs speculatively we lose the intended reduction.
func TestDailyWindowPlan(t *testing.T) {
	db := coverageDB(t)
	execCoverage(t, db, `INSERT INTO market_bar(stock_code,trade_date,period,close_price,data_version)
 SELECT 'A', '2024-01-01'::date + n,'day',n,'v' FROM generate_series(0,59)n`)
	type node struct {
		Node     string `json:"Node Type"`
		Relation string `json:"Relation Name"`
		Loops    int    `json:"Actual Loops"`
		Rows     int    `json:"Actual Rows"`
		Children []node `json:"Plans"`
	}
	for _, ranked := range []bool{false, true} {
		if ranked {
			execCoverage(t, db, "ALTER TABLE market_bar RENAME TO unique_rows; CREATE TEMP TABLE market_bar AS SELECT * FROM unique_rows")
		}
		for _, observed := range []bool{false, true} {
			q := batchStatement("stock_code = ANY($1) AND period = $2 AND trade_date >= $3 AND trade_date <= $4 AND data_version = $5", 6, true, observed)
			var buf []byte
			err := db.QueryRowContext(t.Context(), "EXPLAIN (ANALYZE, FORMAT JSON, TIMING OFF) "+q, "{A}", "day", "2024-01-01", "2024-02-29", "v", 60).Scan(&buf)
			if err != nil {
				t.Fatal(err)
			}
			var records []struct{ Plan node }
			if err := json.Unmarshal(buf, &records); err != nil {
				t.Fatal(err)
			}
			var scans, windows, rankedRows int
			var walk func(node)
			walk = func(n node) {
				if n.Relation == "market_bar" {
					scans += n.Loops
				}
				if n.Node == "WindowAgg" {
					windows += n.Loops
					rankedRows += n.Rows
				}
				for _, c := range n.Children {
					walk(c)
				}
			}
			walk(records[0].Plan)
			t.Logf("ranked=%v observed=%v table scans=%d WindowAgg loops=%d rows=%d", ranked, observed, scans, windows, rankedRows)
			if scans != 1 || ranked != (windows > 0) || ranked != (rankedRows == 60) {
				t.Fatal("unexpected query plan")
			}
		}
	}
}

func TestDailyWindowBounds(t *testing.T) {
	q := marketbar.BatchRangeQuery{Period: valueobject.PeriodDay, DataVersion: "v", Limit: 3,
		Range: valueobject.DateRange{Start: time.Date(2024, 2, 28, 0, 0, 0, 0, time.UTC), End: time.Date(2024, 3, 1, 0, 0, 0, 0, time.UTC)}}
	if !boundedDailyWindow(q) {
		t.Fatal("expected short leap-day range")
	}
	bad := q
	bad.Range.End = bad.Range.Start.AddDate(0, 0, -1)
	if boundedDailyWindow(bad) {
		t.Error("inverted dates")
	}
	bad = q
	bad.DataVersion = "  "
	if boundedDailyWindow(bad) {
		t.Error("blank version")
	}
	bad = q
	bad.Range.End = q.Range.Start.AddDate(350, 0, 0)
	bad.Limit = 120000
	if boundedDailyWindow(bad) {
		t.Error("duration saturation")
	}
}

func TestDailyWindowErrors(t *testing.T) {
	db := coverageDB(t)
	day := time.Date(2024, 2, 29, 0, 0, 0, 0, time.UTC)
	q := marketbar.BatchRangeQuery{StockCodes: []string{"A"}, Period: valueobject.PeriodDay,
		Range: valueobject.DateRange{Start: day, End: day}, DataVersion: "v", Limit: 1}
	repo := NewMarketBarRepository(db)
	// A value that cannot fit in MarketBar.Volume must not become zero.
	execCoverage(t, db, `ALTER TABLE market_bar ALTER COLUMN volume TYPE numeric;
        INSERT INTO market_bar(stock_code,trade_date,period,volume,data_version)
        VALUES ('A','2024-02-29','day',1e30,'v')`)
	if got, err := repo.RangeDailyWindow(t.Context(), q); err == nil || got != nil || !strings.Contains(err.Error(), "scan market_bar batch") {
		t.Fatalf("scan error: %v, %v", got, err)
	}

	// A failing expression in a legacy view also exercises the fallback
	// while the query is being read. The error must reach the caller.
	execCoverage(t, db, `ALTER TABLE market_bar RENAME TO source_bars;
        CREATE TEMP VIEW market_bar AS
        SELECT stock_code,trade_date,period,open_price,high_price,low_price,
          close_price,volume/(volume-volume) AS volume,amount,adj_factor,data_version
        FROM source_bars`)
	ctx, c := replaymetrics.Observe(t.Context())
	if _, err := repo.RangeDailyWindow(ctx, q); err == nil || !strings.Contains(err.Error(), "division by zero") {
		t.Fatalf("row error: %v", err)
	}
	if len(c.Snapshot()) != 0 {
		t.Fatal("error counted as successful query")
	}
	execCoverage(t, db, "ALTER VIEW market_bar RENAME COLUMN volume TO no_volume")
	if _, err := repo.RangeDailyWindow(ctx, q); err == nil || !strings.Contains(err.Error(), "query market_bar batch") {
		t.Fatalf("query error: %v", err)
	}
}
