package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/agoXQ/QuantLab/app/market/domain/marketbar"
	"github.com/agoXQ/QuantLab/app/market/domain/valueobject"
	"github.com/agoXQ/QuantLab/pkg/replaymetrics"
)

func rawDailyRequest() marketbar.BatchRangeQuery {
	start := time.Date(2024, 2, 28, 0, 0, 0, 0, time.UTC)
	return marketbar.BatchRangeQuery{StockCodes: []string{" a ", "A"}, Period: valueobject.PeriodDay, Range: valueobject.DateRange{Start: start, End: start.AddDate(0, 0, 1)}, DataVersion: "v", Limit: 2}
}

func TestRawDailyProofAndPlan(t *testing.T) {
	db := coverageDB(t)
	execCoverage(t, db, `INSERT INTO market_bar(stock_code,trade_date,period,close_price,data_version) VALUES ('A','2024-02-29','day',2,'v')`)
	repo := NewMarketBarRepository(db)
	q := rawDailyRequest()
	check := func(name string, accept bool) {
		t.Helper()
		for _, project := range []bool{true, false} {
			var count int
			ctx := t.Context()
			if !project {
				ctx = replaymetrics.Without(ctx, "projection")
			}
			handled, err := repo.StreamRawDaily(ctx, q, func(b marketbar.RawDailyRow) error {
				count++
				if b.StockCode != "A" || b.Close != 2 || b.Volume != 0 {
					t.Fatalf("%s: invalid value %+v", name, b)
				}
				return nil
			})
			if err != nil || handled != accept || count != map[bool]int{true: 1, false: 0}[accept] {
				t.Fatalf("%s handled=%v count=%d err=%v", name, handled, count, err)
			}
			stmt := rawDailyStatement(project, false)
			args := []any{"{A}", "day", q.Range.Start, q.Range.End, "v"}
			rows, err := db.QueryContext(ctx, stmt, args...)
			if err != nil {
				t.Fatal(err)
			}
			cols, err := rows.Columns()
			if e := rows.Close(); e != nil {
				t.Fatal(e)
			}
			if err != nil || len(cols) != map[bool]int{true: 9, false: 12}[project] {
				t.Fatalf("%s columns=%v err=%v", name, cols, err)
			}
			var plan []byte
			if err := db.QueryRowContext(ctx, "EXPLAIN (ANALYZE,BUFFERS,TIMING OFF,FORMAT JSON) "+stmt, args...).Scan(&plan); err != nil {
				t.Fatal(err)
			}
			type node struct {
				Relation string `json:"Relation Name"`
				Kind     string `json:"Node Type"`
				Loops    int    `json:"Actual Loops"`
				Children []node `json:"Plans"`
			}
			var result []struct{ Plan node }
			if err := json.Unmarshal(plan, &result); err != nil {
				t.Fatal(err)
			}
			var loops int
			var walk func(node)
			walk = func(n node) {
				if n.Relation != "" && !strings.HasPrefix(n.Relation, "pg_") {
					loops += n.Loops
				}
				if (n.Kind == "WindowAgg" || n.Kind == "Sort") && n.Loops != 0 {
					t.Fatalf("unexpected %s", n.Kind)
				}
				for _, child := range n.Children {
					walk(child)
				}
			}
			walk(result[0].Plan)
			if loops != count {
				t.Fatalf("%s relation loops=%d rows=%d", name, loops, count)
			}
		}
	}
	check("regular", true)
	execCoverage(t, db, "CREATE TEMP TABLE inherited_bars() INHERITS (market_bar)")
	check("inheritance", false)
	execCoverage(t, db, "DROP TABLE inherited_bars; ALTER TABLE market_bar RENAME TO all_bars; CREATE TEMP VIEW market_bar AS TABLE all_bars")
	check("view", false)
	execCoverage(t, db, "DROP VIEW market_bar; CREATE TEMP TABLE market_bar AS TABLE all_bars")
	check("no key", false)
	execCoverage(t, db, "CREATE UNIQUE INDEX partial_key ON market_bar(stock_code,trade_date,period,data_version) WHERE period='day'")
	check("partial key", false)
	execCoverage(t, db, "CREATE UNIQUE INDEX full_key ON market_bar(stock_code,trade_date,period,data_version); ALTER TABLE market_bar ALTER COLUMN adj_factor TYPE numeric")
	check("unbounded factor", false)
}

func TestRawDailyOmittedColumns(t *testing.T) {
	db := coverageDB(t)
	q := rawDailyRequest()
	repo := NewMarketBarRepository(db)
	refuse := func() {
		t.Helper()
		if ok, err := repo.StreamRawDaily(t.Context(), q, func(marketbar.RawDailyRow) error { t.Fatal("rejected row delivered"); return nil }); ok || err != nil {
			t.Fatalf("unsafe projection: ok=%v err=%v", ok, err)
		}
		if _, err := repo.RangeDailyWindow(t.Context(), q); err == nil {
			t.Fatal("expected original error")
		}
	}
	execCoverage(t, db, `GRANT SELECT(stock_code,trade_date,period,data_version,open_price,high_price,low_price,close_price,volume,amount) ON market_bar TO pg_monitor; SET ROLE pg_monitor`)
	refuse()
	execCoverage(t, db, "RESET ROLE; ALTER TABLE market_bar DROP COLUMN adj_factor")
	refuse()
}

func TestRawDailyStreamErrors(t *testing.T) {
	db := coverageDB(t)
	q := rawDailyRequest()
	repo := NewMarketBarRepository(db)
	emit := func(marketbar.RawDailyRow) error { return nil }
	ctx, c := replaymetrics.Observe(t.Context())
	if ok, err := repo.StreamRawDaily(ctx, q, emit); !ok || err != nil || c.Snapshot()["empty_queries"] != 1 {
		t.Fatalf("empty ok=%v err=%v", ok, err)
	}
	q.Limit = 1
	if ok, err := repo.StreamRawDaily(ctx, q, emit); ok || err != nil || c.Snapshot()["ordinary_sql"] != 1 {
		t.Fatal("exceeded per-stock limit")
	}
	q = rawDailyRequest()
	execCoverage(t, db, `INSERT INTO market_bar(stock_code,trade_date,period,close_price,data_version) VALUES ('A','2024-02-28','day',1,'v'),('A','2024-02-29','day',2,'v')`)
	stopped := errors.New("stop after first row")
	n := 0
	if _, err := repo.StreamRawDaily(ctx, q, func(marketbar.RawDailyRow) error { n++; return stopped }); !errors.Is(err, stopped) || n != 1 || db.Stats().InUse != 0 {
		t.Fatalf("callback rows=%d err=%v", n, err)
	}
	cancelCtx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := repo.StreamRawDaily(cancelCtx, q, emit); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	execCoverage(t, db, `ALTER TABLE market_bar ALTER COLUMN volume TYPE numeric; UPDATE market_bar SET volume=1e30`)
	if _, err := repo.StreamRawDaily(ctx, q, emit); err == nil || !strings.Contains(err.Error(), "scan market_bar batch") {
		t.Fatal("expected volume overflow", err)
	}
}
