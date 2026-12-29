package marketingest

import (
	"encoding/json"
	"slices"
	"testing"
	"time"
)

// Synthetic unbroken history spans several batches and two 60-month pages.
// Run against a disposable database, with no concurrent readers when comparing
// pg_stat_user_tables deltas. Timings are diagnostics, not an SLA.
func TestStockSeriesLongWindow(t *testing.T) {
	db := quoteDB(t)
	db.SetMaxOpenConns(1)
	const first = "2004-01-01"
	const end = "2014-12-17"
	quoteSeed(t, db, first, "2014-12-31")
	quoteExec(t, db, `
 WITH dates AS (
  SELECT s.trade_date,ds.dataset FROM market_ingest.session s
  CROSS JOIN unnest(array['daily','adj_factor']) ds(dataset)
  WHERE s.source='daoshare' AND s.is_open AND s.trade_date BETWEEN $1 AND $2
   AND NOT EXISTS (SELECT 1 FROM market_ingest.daily_revision v WHERE v.source=s.source
    AND v.dataset=ds.dataset AND v.trade_date=s.trade_date)
 ), published AS (
  INSERT INTO market_ingest.daily_revision(source,dataset,trade_date,field_version,visible_at,row_count,fingerprint)
  SELECT 'daoshare',dataset,trade_date,1,trade_date::timestamptz,1,'quote-long' FROM dates
  RETURNING id,dataset
 )
 INSERT INTO market_ingest.daily_revision_row(revision_id,ordinal,object_code,payload)
 SELECT id,1,'600693.SH',CASE WHEN dataset='daily' THEN $3::jsonb ELSE $4::jsonb END FROM published`, first, end, quotePrice, quoteFactor)
	quoteExec(t, db, `INSERT INTO market_ingest.daily_price(source,dataset,trade_date,ts_code,open,high,low,close,vol,amount)
 SELECT 'daoshare','daily',trade_date,'600693.SH',9,12,8,10,3,5 FROM market_ingest.session
 WHERE source='daoshare' AND is_open AND trade_date BETWEEN $1 AND $2 ON CONFLICT DO NOTHING`, first, end)
	quoteExec(t, db, `INSERT INTO market_ingest.market_overview
 SELECT source,trade_date,1,1,0,0,0,5000 FROM market_ingest.session WHERE source='daoshare'
 AND is_open AND trade_date BETWEEN $1 AND $2 ON CONFLICT DO NOTHING`, first, end)
	quoteExec(t, db, "ANALYZE market_ingest.daily_revision; ANALYZE market_ingest.daily_revision_row")
	chart := NewStockChart(db, "")
	ctx := t.Context()
	now := quoteDay("2015-01-01")
	count := func() int64 {
		t.Helper()
		var n int64
		if _, e := db.ExecContext(ctx, "SELECT pg_stat_force_next_flush()"); e != nil {
			t.Logf("revision statistics unavailable: %v", e)
			return -1
		}
		if e := db.QueryRowContext(ctx, `SELECT seq_tup_read+idx_tup_fetch FROM pg_stat_user_tables
   WHERE schemaname='market_ingest' AND relname='daily_revision_row'`).Scan(&n); e != nil {
			t.Fatal(e)
		}
		return n
	}
	for _, period := range []string{"history", "day", "week", "month"} {
		q := StockSeriesQuery{Code: "600693", Period: period, Adjustment: "pre", To: end, Limit: 60}
		prior := ""
		for page := 1; page <= 2; page++ {
			var p stockSeriesPage
			var durations []time.Duration
			startCount := count()
			for sample := 0; sample < 5; sample++ {
				begin := time.Now()
				var b []byte
				var err error
				if period == "history" {
					b, err = chart.History(ctx, q.Code, "", q.To, 60)
				} else {
					b, err = chart.StockSeries(ctx, q, now)
				}
				durations = append(durations, time.Since(begin))
				p = stockSeriesPage{}
				if err != nil || json.Unmarshal(b, &p) != nil || len(p.Items) != 60 {
					t.Fatal(period, page, len(p.Items), err)
				}
			}
			n := count()
			slices.Sort(durations)
			if n >= 0 && startCount >= 0 {
				t.Logf("%s page=%d n=5 P50=%s P95=%s revision_rows=%.1f", period, page, durations[2], durations[4], float64(n-startCount)/5)
			} else {
				t.Logf("%s page=%d n=5 P50=%s P95=%s", period, page, durations[2], durations[4])
			}
			if period == "history" {
				q.To = quoteDay(p.Items[0].TradeDate).AddDate(0, 0, -1).Format(time.DateOnly)
				continue
			}
			if prior != "" && p.Items[59].TradeDate >= prior {
				t.Fatal("overlap", period)
			}
			if p.NextBefore == nil || p.AnchorDate == nil || *p.AnchorDate != end || *p.NextBefore != p.Items[0].PeriodStart {
				t.Fatal(period, page, p)
			}
			for _, bar := range p.Items {
				if bar.Volume == nil || *bar.Volume <= 0 || bar.Previous == nil || *bar.Previous != 10 || bar.High != 12 || bar.Close != 10 {
					t.Fatal(period, bar)
				}
				var n int
				first, last := periodBounds(quoteDay(bar.TradeDate), period)
				for d := first; !d.After(last) && !d.After(quoteDay(end)); d = d.AddDate(0, 0, 1) {
					if d.Weekday() != time.Saturday && d.Weekday() != time.Sunday {
						n++
					}
				}
				if *bar.Volume != float64(n*300) {
					t.Fatalf("truncated %s %s: got %f wanted %d", period, bar.PeriodStart, *bar.Volume, n*300)
				}
			}
			prior = *p.NextBefore
			q.Before, q.Version, q.EffectiveTo, q.AnchorDate = prior, p.Version, p.EffectiveTo, *p.AnchorDate
		}
	}
}
