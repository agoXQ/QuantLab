package marketingest

import (
	"database/sql"
	"encoding/json"
	"errors"
	"testing"
	"time"
)

func TestStockSeriesPage(t *testing.T) {
	db := quoteDB(t)
	const from = "2024-04-01"
	const to = "2024-04-10"
	quoteSeed(t, db, from, "2024-04-12")
	for _, n := range []int{1, 2, 3, 4, 5, 8, 9, 10, 11} {
		day := quoteDay(from).AddDate(0, 0, n-1).Format(time.DateOnly)
		price, factor := quotePrice, `{"ts_code":"600693.SH","adj_factor":1}`
		if n >= 9 {
			price = `{"ts_code":"600693.SH","open":5,"high":7,"low":4,"close":6,"vol":2,"amount":4}`
			factor = quoteFactor
		}
		quotePublish(t, db, "daily", day, "", "full", false, price)
		quotePublish(t, db, "adj_factor", day, "", "full", false, factor)
	}
	chart := NewStockChart(db, "")
	q := StockSeriesQuery{Code: "600693", Period: "week", Adjustment: "pre", Limit: 1, To: to}
	now := time.Date(2024, 4, 11, 18, 59, 59, 0, shanghai)
	fetch := func(q StockSeriesQuery) (stockSeriesPage, error) {
		t.Helper()
		var p stockSeriesPage
		b, e := chart.StockSeries(t.Context(), q, now)
		if e == nil {
			e = json.Unmarshal(b, &p)
		}
		return p, e
	}
	p, e := fetch(q)
	if e != nil || p.Code != quoteSymbol || p.Version == "" || *p.AnchorDate != to || p.EffectiveTo != to ||
		len(p.Items) != 1 || p.Items[0].Completion != "open" || p.Items[0].High != 7 || *p.Items[0].Previous != 5 || *p.NextBefore != "2024-04-08" {
		t.Fatal(p, e)
	}
	page := q
	page.Before, page.AnchorDate, page.Version, page.EffectiveTo = *p.NextBefore, *p.AnchorDate, p.Version, p.EffectiveTo
	prev, e := fetch(page)
	if e != nil || prev.Version != p.Version || *prev.AnchorDate != *p.AnchorDate || prev.EffectiveTo != to || prev.NextBefore != nil ||
		len(prev.Items) != 1 || prev.Items[0].FirstDate != from || prev.Items[0].TradeDate != "2024-04-05" ||
		*prev.Items[0].Volume != 1500 || prev.Items[0].Close != 5 || prev.Items[0].Previous != nil {
		t.Fatal(prev, e)
	}
	wrong := page
	wrong.AnchorDate = "2024-04-09"
	if _, e = fetch(wrong); !errors.Is(e, ErrSeriesChanged) {
		t.Fatal("accepted changed anchor", e)
	}
	wrong = page
	wrong.EffectiveTo = "2024-04-11"
	if _, e = fetch(wrong); !errors.Is(e, ErrSeriesChanged) {
		t.Fatal("accepted expanded window", e)
	}
	now = now.Add(time.Second)
	rolling := page
	rolling.To = ""
	if p, e = fetch(rolling); e != nil || p.EffectiveTo != to || *p.AnchorDate != to {
		t.Fatal("crossed 19:00", p, e)
	}
	missing := q
	missing.Code = "600693.SZ"
	if _, e = fetch(missing); !errors.Is(e, sql.ErrNoRows) {
		t.Fatal("accepted different exchange", e)
	}
	quotePublish(t, db, "adj_factor", "2024-04-05", "", "full", true)
	if _, e = fetch(page); !errors.Is(e, ErrSeriesChanged) {
		t.Fatal("version mismatch", e)
	}
	if _, e = fetch(q); !errors.Is(e, ErrSeriesFactor) {
		t.Fatal("missing preceding factor", e)
	}
	q.Adjustment = "none"
	if p, e = fetch(q); e != nil || p.Items[0].High != 12 || *p.Items[0].Previous != 10 {
		t.Fatal(p, e)
	}
	quotePublish(t, db, "daily", "2024-04-09", "", "full", true)
	if _, e = fetch(q); !errors.Is(e, ErrSeriesGap) {
		t.Fatal("bridged withdrawn release", e)
	}
	quoteSeed(t, db, "2024-04-13", "2024-04-14")
	q.To = "2024-04-14"
	now = quoteDay("2024-04-16")
	if p, e = fetch(q); e != nil || p.AnchorDate != nil || p.Items == nil || len(p.Items) != 0 || p.NextBefore != nil {
		t.Fatal("empty", p, e)
	}
}
