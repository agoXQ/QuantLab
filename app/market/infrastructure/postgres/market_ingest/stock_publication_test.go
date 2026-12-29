package marketingest

import (
	"database/sql"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/agoXQ/QuantLab/app/market/infrastructure/postgres"
)

const quoteSymbol = "600693.SH"

func quoteDB(t *testing.T) *sql.DB {
	t.Helper()
	dsn := os.Getenv("QUOTE_SERIES_TEST_DSN")
	if dsn == "" {
		t.Skip("requires a disposable QUOTE_SERIES_TEST_DSN")
	}
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	if err := EnsureDashboardSchema(t.Context(), db); err != nil {
		t.Fatal(err)
	}
	if err := postgres.EnsureSchema(t.Context(), db); err != nil {
		t.Fatal(err)
	}
	return db
}

func quoteExec(t *testing.T, db *sql.DB, q string, args ...any) {
	t.Helper()
	if _, err := db.ExecContext(t.Context(), q, args...); err != nil {
		t.Fatal(err)
	}
}

func quoteDay(s string) time.Time {
	d, e := time.Parse(time.DateOnly, s)
	if e != nil {
		panic(e)
	}
	return d
}

func quoteSeed(t *testing.T, db *sql.DB, start, end string) {
	t.Helper()
	quoteExec(t, db, `INSERT INTO market_ingest.security_reference(source,dataset,ts_code,list_date,list_status)
 VALUES ('daoshare','stock_basic','600693.SH',$1,'L')
 ON CONFLICT (source,dataset,ts_code,list_status) DO UPDATE SET list_date=excluded.list_date`, start)
	quoteExec(t, db, `INSERT INTO market_ingest.session(source,trade_date,is_open)
 SELECT 'daoshare',d,extract(isodow FROM d)<=5 FROM generate_series($1::date,$2::date,'1 day') d
 ON CONFLICT (source,trade_date) DO UPDATE SET is_open=excluded.is_open`, start, end)
	quoteExec(t, db, `INSERT INTO market_ingest.daily_price(source,dataset,ts_code,trade_date,close)
 VALUES ('daoshare','daily','600693.SH',$1,999) ON CONFLICT DO NOTHING`, start)
}

func quotePublish(t *testing.T, db *sql.DB, ds, day, visible, scope string, withdrawn bool, rows ...string) {
	t.Helper()
	if visible == "" {
		visible = day + " 16:00:00+08"
	}
	var id int64
	err := db.QueryRowContext(t.Context(), `INSERT INTO market_ingest.daily_revision
 (source,dataset,trade_date,field_version,visible_at,observed_at,row_count,fingerprint,revision_scope,withdrawn)
 VALUES ('daoshare',$1,$2,1,$3,$3,$4,'quote-fixture',$5,$6) RETURNING id`, ds, day, visible, len(rows), scope, withdrawn).Scan(&id)
	if err != nil {
		t.Fatal(err)
	}
	for i, row := range rows {
		quoteExec(t, db, `INSERT INTO market_ingest.daily_revision_row(revision_id,ordinal,object_code,payload)
  VALUES ($1,$2,$3::jsonb->>'ts_code',$3::jsonb)`, id, i+1, row)
	}
}

const quotePrice = `{"ts_code":"600693.SH","open":9,"high":12,"low":8,"close":10,"vol":3,"amount":5}`
const quoteFactor = `{"ts_code":"600693.SH","adj_factor":2}`

func TestStockPublication(t *testing.T) {
	db := quoteDB(t)
	const day = "2024-03-04"
	quoteSeed(t, db, day, day)
	quotePublish(t, db, "daily", day, "", "full", false, quotePrice)
	quotePublish(t, db, "adj_factor", day, "", "full", false, quoteFactor)
	quotePublish(t, db, "adj_factor", day, "", "partial", true, `{"ts_code":"600000.SH"}`)
	snapshot, err := LatestSnapshot(t.Context(), db, DailySource)
	if err != nil {
		t.Fatal(err)
	}
	quotePublish(t, db, "adj_factor", day, "", "partial", false, `{"ts_code":"600693.SH","adj_factor":3}`)
	quotePublish(t, db, "adj_factor", day, "2024-03-05 02:00+08", "partial", false, `{"ts_code":"600693.SH","adj_factor":4}`)
	read := func(snapshot int64, cutoff time.Time, adjust bool) (*stockQuote, error) {
		t.Helper()
		tx, e := db.BeginTx(t.Context(), &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
		if e != nil {
			t.Fatal(e)
		}
		defer tx.Rollback()
		s, e := resolveStock(t.Context(), tx, "600693", day, cutoff)
		if e != nil {
			t.Fatal(e)
		}
		if snapshot != 0 {
			s.version = snapshot
		}
		days, e := s.days(t.Context(), day, day, adjust)
		if e != nil {
			t.Fatal(e)
		}
		return days[day].quote(day, adjust)
	}
	cutoff := VisibilityCutoff(quoteDay(day))
	got, e := read(snapshot, cutoff, true)
	if e != nil || got.Close != 10 || got.Factor != 2 {
		t.Fatalf("other symbol's partial withdrawal hid the stock at pinned snapshot: got %+v, %v; want close 10 factor 2", got, e)
	}
	if *got.Volume != 300 || *got.Amount != 5000 {
		t.Fatal("missing unit conversion", got)
	}
	got, e = read(0, cutoff, true)
	if e != nil || got.Factor != 3 {
		t.Fatal("visible partial lost or future factor leaked", got, e)
	}
	got, e = read(0, quoteDay("2024-03-06"), true)
	if e != nil || got.Factor != 4 {
		t.Fatal("latest visible factor", got, e)
	}
	for _, tc := range []struct {
		scope    string
		withdraw bool
		rows     []string
	}{
		{"partial", true, []string{quoteFactor}}, {"full", false, nil}, {"full", true, nil},
		{"full", false, []string{quoteFactor, quoteFactor}},
		{"full", false, []string{`{"ts_code":"600693.SH","adj_factor":0}`}},
		{"full", false, []string{`{"ts_code":"600693.SH","adj_factor":-1}`}},
		{"full", false, []string{`{"ts_code":"600693.SH","adj_factor":"NaN"}`}},
	} {
		quotePublish(t, db, "adj_factor", day, "", tc.scope, tc.withdraw, tc.rows...)
		if _, e = read(0, cutoff, true); !errors.Is(e, ErrSeriesFactor) {
			t.Fatalf("accepted bad factor %+v: %v", tc, e)
		}
		if _, e = read(0, cutoff, false); e != nil {
			t.Fatal("raw quote requires factor", e)
		}
	}
	quotePublish(t, db, "daily", day, "", "partial", true, quotePrice)
	if _, e = read(0, cutoff, false); !errors.Is(e, ErrSeriesGap) {
		t.Fatal("resurrected withdrawn price", e)
	}
	quotePublish(t, db, "daily", day, "", "full", false)
	if _, e = read(0, cutoff, false); !errors.Is(e, ErrSeriesGap) {
		t.Fatal("resurrected missing price", e)
	}
	quotePublish(t, db, "daily", day, "", "full", true)
	quotePublish(t, db, "daily", day, "", "partial", false, quotePrice)
	if _, e = read(0, cutoff, false); !errors.Is(e, ErrSeriesGap) {
		t.Fatal("partial replaced withdrawn market coverage", e)
	}
}

func TestStockPublicationLimit(t *testing.T) {
	before := time.Date(2026, 12, 23, 10, 59, 59, 0, time.UTC)
	after := before.Add(time.Second)
	for _, tc := range []struct {
		now          time.Time
		to, expected string
		cutoff       time.Time
	}{
		{before, "", "2026-12-22", before},
		{after, "", "2026-12-23", after},
		{before, "2026-12-24", "2026-12-22", VisibilityCutoff(quoteDay("2026-12-22"))},
		{after, "2026-12-15", "2026-12-15", VisibilityCutoff(quoteDay("2026-12-15"))},
	} {
		if got, c := stockPublicationLimit(tc.now, tc.to); got != tc.expected || !c.Equal(tc.cutoff) {
			t.Fatal(tc, got, c)
		}
	}
}
