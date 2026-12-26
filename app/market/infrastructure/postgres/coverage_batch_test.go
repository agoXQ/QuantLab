package postgres

import (
	"database/sql"
	"fmt"
	"github.com/lib/pq"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/agoXQ/QuantLab/app/market/pb"
	"github.com/agoXQ/QuantLab/pkg/replaymetrics"
)

func coverageBatchFixture(t *testing.T, n int) (*sql.DB, *pb.CoverageRequest) {
	t.Helper()
	db := coverageDB(t)
	execCoverage(t, db, fmt.Sprintf(`INSERT INTO security SELECT s,lpad(s::text,6,'0'),null,null FROM generate_series(1,%d) s;
        INSERT INTO trading_calendar SELECT '2000-01-01'::date+d,d<>1 FROM generate_series(0,2)d;
        INSERT INTO market_bar SELECT stock_code,trade_date,'day',1,2,1,2,CASE WHEN id=129 THEN 0 ELSE 9 END,8,1,'v' FROM security CROSS JOIN trading_calendar;
        ANALYZE market_bar;`, n))
	return db, &pb.CoverageRequest{Codes: coverageCodes(n), Start: "2000-01-03", End: "2000-01-03", Warmup: 1, DataVersion: "v"}
}

func TestCoveragePackedSlices(t *testing.T) {
	db, q := coverageBatchFixture(t, 5166)
	execCoverage(t, db, `DELETE FROM market_bar WHERE stock_code in ('000001','000129','005166');
        UPDATE security SET delisting_date='2000-01-03' WHERE id=128;
        UPDATE market_bar SET amount=NULL WHERE stock_code='002121';
        UPDATE market_bar SET open_price=-1 WHERE stock_code='000131';
        UPDATE market_bar SET stock_code='x,"\"' WHERE stock_code='000130';
        UPDATE security SET stock_code='x,"\"' WHERE stock_code='000130';`)
	q.Codes[129] = `x,"\"`
	q.Codes[125] = "新,股"
	slices.Reverse(q.Codes)
	tx := coverageView(t, db)
	ctx, m := replaymetrics.Observe(t.Context())
	var rows, ref coverageRecorder
	want, err := PreviewWithRows(replaymetrics.Without(t.Context(), "packed"), db, tx, q, true, &ref)
	if err != nil {
		t.Fatal(err)
	}
	got, err := PreviewWithRows(ctx, db, tx, q, true, &rows)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) || !reflect.DeepEqual(rows, ref) || rows.starts != 1 {
		t.Fatalf("slices changed coverage or stream %v vs %v", got.CoverageResult, want.CoverageResult)
	}
	c := m.Snapshot()
	if c["source_sql"] != 41 || c["source_path_packed"] != 1 || c["source_codes"] != 5166 || c["source_scans"] != 1 || c["source_completed"] != 1 || c["metadata_queries"] != 1 || c["source_rows"] != int64(len(rows.bars)) || c["source_field_bytes"] <= c["source_bytes"] || c["source_canonical_bytes"] != c["source_bytes"] {
		t.Fatalf("need 41 disjoint queries and one completed coverage: %v", c)
	}
	trace := m.Reads()[0]
	if trace.Requested == trace.Ordered || trace.Mode != "strict" || len(trace.Batches) != 41 || trace.Batches[40].From != 5120 || trace.Batches[40].To != 5166 {
		t.Fatal("missing or unordered traversal", trace)
	}
}

func TestCoveragePackedGuard(t *testing.T) {
	db, q := coverageBatchFixture(t, 1000)
	check := func(n int, path string) {
		t.Helper()
		q.Codes = q.Codes[:n]
		tx := coverageView(t, db)
		defer tx.Rollback()
		ctx, m := replaymetrics.Observe(t.Context())
		out, err := PreviewWithRows(ctx, db, tx, q, false, new(observedRows))
		if err != nil || !out.Ready || m.Snapshot()["source_path_"+path] != 1 {
			t.Fatalf("wanted %s, got %v err=%v", path, m.Snapshot(), err)
		}
	}
	check(999, "legacy")
	check(1000, "packed")
	// A unique key alone does not provide a selective stock/date lookup.
	execCoverage(t, db, `ALTER TABLE market_bar DROP CONSTRAINT market_bar_stock_code_trade_date_period_data_version_key;
        DROP INDEX market_bar_stock_code_trade_date_idx;
        ALTER TABLE market_bar ADD UNIQUE(trade_date,stock_code,period,data_version)`)
	check(1000, "legacy")
	execCoverage(t, db, `CREATE INDEX bar_stock_date ON market_bar(stock_code,trade_date);
        ALTER TABLE market_bar ALTER COLUMN amount TYPE numeric`)
	check(1000, "legacy")
	execCoverage(t, db, `ALTER TABLE market_bar ALTER COLUMN amount TYPE numeric(20,4)`)
	check(1000, "packed")
}

type correctingRows struct {
	observedRows
	update func()
}

func (r *correctingRows) StoreDay(c string, d int, v string) error {
	if r.update != nil {
		r.update()
		r.update = nil
	}
	return r.observedRows.StoreDay(c, d, v)
}

func TestCoveragePackedRevision(t *testing.T) {
	db, q := coverageBatchFixture(t, 1000)
	var pid int
	if e := db.QueryRow("select pg_backend_pid()").Scan(&pid); e != nil {
		t.Fatal(e)
	}
	ns := fmt.Sprintf("coverage_revision_%d", pid)
	execCoverage(t, db, "CREATE SCHEMA "+ns)
	t.Cleanup(func() {
		if _, e := db.Exec("DROP SCHEMA " + ns + " CASCADE"); e != nil {
			t.Error(e)
		}
	})
	// Mirror the temporary fixture in a unique namespace for a concurrent writer.
	execCoverage(t, db, `CREATE TABLE `+ns+`.market_bar (LIKE market_bar INCLUDING ALL);
         INSERT INTO `+ns+`.market_bar SELECT * FROM market_bar;
         SET search_path=`+ns+`,pg_temp`)
	tx := coverageView(t, db)
	writer, err := sql.Open("postgres", os.Getenv("COVERAGE_SCAN_TEST_DSN"))
	if err != nil {
		t.Fatal(err)
	}
	defer writer.Close()
	sink := &correctingRows{update: func() {
		execCoverage(t, writer, "UPDATE "+ns+".market_bar SET open_price=8 WHERE stock_code='001000'")
	}}
	ctx, m := replaymetrics.Observe(t.Context())
	if out, e := PreviewWithRows(ctx, db, tx, q, false, sink); e != nil || !out.Ready || !strings.HasPrefix(sink.bars["001000@2"], "1.") || m.Snapshot()["source_sql"] != 8 {
		t.Fatalf("mixed view %v %v %v", e, sink.bars["001000@2"], m.Snapshot())
	}
	// The next snapshot must see the revision. Keep the original session's temp tables.
	if e := tx.Rollback(); e != nil {
		t.Fatal(e)
	}
	fresh := coverageView(t, db)
	var rows observedRows
	if out, e := PreviewWithRows(t.Context(), db, fresh, q, false, &rows); e != nil || !out.Ready || !strings.HasPrefix(rows.bars["001000@2"], "8.") {
		t.Fatalf("stale next preview: %v %v", e, rows.bars["001000@2"])
	}
}
func TestCoverageSizes(t *testing.T) {
	for _, tc := range []struct{ n, b int }{{0, 0}, {-1, 0}, {1, 128}, {1364, 128}, {1910, 91}, {174762, 1}, {174763, 0}, {int(^uint(0) >> 1), 0}} {
		if b := coverageBatchSize(tc.n); b != tc.b {
			t.Errorf("%d days got %d want %d", tc.n, b, tc.b)
		}
	}
}
func TestCoveragePackedPlan(t *testing.T) {
	db, q := coverageBatchFixture(t, 5166)
	tx := coverageView(t, db)
	for _, codes := range [][]string{q.Codes[:128], q.Codes[2560:2688], q.Codes[5120:]} {
		var plan string
		if err := tx.QueryRowContext(t.Context(), "EXPLAIN (ANALYZE,BUFFERS,TIMING OFF,FORMAT JSON) "+coveragePackedSQL, pq.Array(codes), "2000-01-01", q.End, q.DataVersion, false, false).Scan(&plan); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(plan, `"Node Type": "Seq Scan"`) || !strings.Contains(plan, `"Index Cond"`) || !strings.Contains(plan, `"Temp Written Blocks": 0`) {
			t.Fatalf("invalid coverage plan: %s", plan)
		}
	}
}
