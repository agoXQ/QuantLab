package marketdata_test

import (
	"database/sql"
	"os"
	"reflect"
	"strconv"
	"testing"
	"time"

	dom "github.com/agoXQ/QuantLab/app/backtest/domain/marketdata"
	"github.com/agoXQ/QuantLab/app/backtest/infrastructure/marketdata"
	"github.com/agoXQ/QuantLab/app/market/domain/valueobject"
	"github.com/agoXQ/QuantLab/app/market/infrastructure/postgres"
	"github.com/agoXQ/QuantLab/pkg/replaymetrics"
)

// Exercise the real driver and the opt-in from the adapter. Only this
// connection's temporary table is changed.
func rawDailyDB(t testing.TB) *sql.DB {
	t.Helper()
	dsn := os.Getenv("COVERAGE_SCAN_TEST_DSN")
	if dsn == "" {
		t.Skip("requires an isolated test database")
	}
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	db.SetMaxOpenConns(1)
	if _, err = db.ExecContext(t.Context(), `CREATE TEMP TABLE market_bar(
 stock_code varchar(32), trade_date date, period varchar(8), open_price numeric(20,6), high_price numeric(20,6),
 low_price numeric(20,6), close_price numeric(20,6), volume bigint, amount numeric(20,4), adj_factor numeric(20,6),
 data_version varchar(32), UNIQUE(stock_code,trade_date,period,data_version))`); err != nil {
		t.Fatal(err)
	}
	return db
}

func TestRawDailyProjection(t *testing.T) {
	db := rawDailyDB(t)
	if _, err := db.ExecContext(t.Context(), `INSERT INTO market_bar VALUES
 ('A','2024-02-29','day',1,2,0,1.234567,23,456.7891,1,'v'),
 ('A','2024-02-28','day',null,null,null,null,null,null,null,'v'),
 ('A','2024-02-29','day',3,3,3,3,3,3,3,'other'),
 ('A','2024-02-29','week',4,4,4,4,4,4,4,'v')`); err != nil {
		t.Fatal(err)
	}
	repo := postgres.NewMarketBarRepository(db)
	a := marketdata.NewFromMarketServiceWithBars(nil, repo, valueobject.AdjustmentNone)
	q := dom.BarsRequest{StockCodes: []string{"A", "A", " a ", "B"}, DataVersion: "v"}
	q.Range.Start = time.Date(2024, 2, 28, 0, 0, 0, 0, time.UTC)
	q.Range.End = q.Range.Start.AddDate(0, 0, 1)
	want, err := a.LoadBars(replaymetrics.Without(t.Context(), "daily"), q)
	if err != nil {
		t.Fatal(err)
	}
	ctx, c := replaymetrics.Observe(t.Context())
	got, err := a.LoadBars(ctx, q)
	m := c.Snapshot()
	if err != nil || !reflect.DeepEqual(want, got) || len(got["A"]) != 2 || got["A"][0].Close != 0 || got["A"][1].Close != 1.234567 || got[" a "] == nil || got["B"] == nil {
		t.Fatalf("mapping got=%v want=%v err=%v", got, want, err)
	}
	if m["ordinary_projected"] != 1 || m["ordinary_sql"] != 1 || m["ordinary_stream_rows"] != 2 || m["ordinary_rows"] != 4 || m["direct_queries"] != 1 {
		t.Fatalf("expected one guarded eight-column stream and two source rows, got %v", m)
	}
	for _, tt := range []struct {
		disabled            []string
		projected, unsorted int64
	}{{nil, 1, 1}, {[]string{"projection"}, 0, 1}, {[]string{"dayorder"}, 1, 0}, {[]string{"projection", "dayorder"}, 0, 0}} {
		trial, metrics := replaymetrics.Observe(replaymetrics.Without(t.Context(), tt.disabled...))
		bars, err := a.LoadBars(trial, q)
		mm := metrics.Snapshot()
		if err != nil || !reflect.DeepEqual(bars, want) || mm["ordinary_projected"] != tt.projected || mm["ordinary_unsorted"] != tt.unsorted {
			t.Fatalf("disabled=%v: counters=%v err=%v", tt.disabled, mm, err)
		}
	}
	// A table lacking a unique key must not be read by the new branch.
	if _, err := db.ExecContext(t.Context(), `ALTER TABLE market_bar RENAME TO old_bars; CREATE TEMP TABLE market_bar AS TABLE old_bars`); err != nil {
		t.Fatal(err)
	}
	ctx, c = replaymetrics.Observe(t.Context())
	got, err = a.LoadBars(ctx, q)
	m = c.Snapshot()
	if err != nil || !reflect.DeepEqual(got, want) || m["ordinary_rejected"] != 1 || m["ordinary_sql"] != 2 || m["ranked_queries"] != 1 || m["ordinary_stream_rows"] != 0 {
		t.Fatalf("unexpected fallback %v, %v", m, err)
	}
}
func BenchmarkRawDailyPostgres(b *testing.B) {
	db := rawDailyDB(b)
	codes := make([]string, 128)
	for i := range codes {
		codes[i] = strconv.Itoa(i)
	}
	a := marketdata.NewFromMarketServiceWithBars(nil, postgres.NewMarketBarRepository(db), valueobject.AdjustmentNone)
	q := dom.BarsRequest{StockCodes: codes, DataVersion: "v"}
	q.Range.Start = time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
	q.Range.End = q.Range.Start.AddDate(0, 0, 85)
	if _, err := db.ExecContext(b.Context(), `INSERT INTO market_bar
 SELECT s::text,'2024-01-01'::date+d,'day',1,2,0,1.234567,23,456.7891,1,'v'
 FROM generate_series(0,127) s,generate_series(0,59) d ORDER BY s,d DESC;
 ANALYZE market_bar`); err != nil {
		b.Fatal(err)
	}
	for _, tc := range []struct {
		name     string
		disabled []string
	}{
		{"copy", []string{"fill"}}, {"fill", nil},
	} {
		b.Run(tc.name, func(b *testing.B) {
			ctx := replaymetrics.Without(b.Context(), tc.disabled...)
			observed, c := replaymetrics.Observe(ctx)
			if _, err := a.LoadBars(observed, q); err != nil {
				b.Fatal(err)
			}
			m := c.Snapshot()
			if m["ordinary_stream_rows"] != 128*60 {
				b.Fatal(m)
			}
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				got, err := a.LoadBars(ctx, q)
				if err != nil || len(got["0"]) != 60 {
					b.Fatal(err)
				}
			}
			b.ReportMetric(float64(m["ordinary_capacity"]), "bar-cap/op")
			b.ReportMetric(float64(m["ordinary_window_peak"]), "peak-bars/op")
		})
	}
}
