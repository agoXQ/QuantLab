package marketingest

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/agoXQ/QuantLab/app/market/infrastructure/provider/tushare"
)

type quoteRoundTrip func(*http.Request) (*http.Response, error)

func (rt quoteRoundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return rt(r) }

func quoteClient(t *testing.T, chart *StockChart, charge func(context.Context) error, rt quoteRoundTrip) {
	t.Helper()
	var err error
	chart.provider, err = tushare.NewClient("fixture", tushare.WithBeforeRequest(charge), tushare.WithHTTPClient(&http.Client{Transport: rt}))
	if err != nil {
		t.Fatal(err)
	}
}

func TestIntradaySessions(t *testing.T) {
	db := quoteDB(t)
	const to = "2026-12-28"
	quoteSeed(t, db, "2026-12-18", to)
	quoteExec(t, db, `UPDATE market_ingest.session SET is_open=false WHERE source='daoshare' AND trade_date='2026-12-23'`)
	const suspend = `{"ts_code":"600693.SH","suspend_type":"S","suspend_timing":""}`
	quotePublish(t, db, "suspend_d", "2026-12-21", "", "full", false, suspend)
	quotePublish(t, db, "suspend_d", "2026-12-22", "", "full", false, `{"ts_code":"600693.SH","suspend_type":"S","suspend_timing":"10:00"}`)
	quotePublish(t, db, "suspend_d", "2026-12-24", "", "full", false, suspend, `{"ts_code":"600693.SH","suspend_type":"R"}`)
	quotePublish(t, db, "suspend_d", "2026-12-25", "", "full", false, suspend)
	quotePublish(t, db, "suspend_d", "2026-12-25", "", "partial", true, suspend)
	quotePublish(t, db, "suspend_d", to, "2026-12-28 09:00+08", "full", false, suspend)
	quotePublish(t, db, "daily", to, "2026-12-28 09:30+08", "full", false, quotePrice)
	now := time.Date(2026, 12, 28, 9, 30, 0, 0, shanghai)
	chart := NewStockChart(db, "")
	fetch := func(when time.Time) intradaySchedule {
		t.Helper()
		data, e := chart.IntradaySessions(t.Context(), "600693", "", when)
		if e != nil {
			t.Fatal(e)
		}
		var resp intradaySchedule
		if e = json.Unmarshal(data, &resp); e != nil {
			t.Fatal(e)
		}
		return resp
	}
	r := fetch(now)
	expected := []intradayDate{{"2026-12-21", true}, {"2026-12-22", false}, {"2026-12-24", false}, {"2026-12-25", false}, {to, false}}
	if r.Code != quoteSymbol || r.AsOf != to || r.ServerTime != "2026-12-28T09:30:00+08:00" || !slices.Equal(r.Days, expected) {
		t.Fatal(r)
	}
	if early := fetch(now.Add(-time.Second)); early.Days[0].Date != "2026-12-18" || early.Days[4].Date != "2026-12-25" {
		t.Fatal(early)
	}
}

func calendarBatch() tushare.ResponseData {
	data := tushare.ResponseData{Fields: []string{"is_open", "cal_date"}}
	for d := quoteDay("2025-11-28"); !d.After(quoteDay("2025-12-28")); d = d.AddDate(0, 0, 1) {
		data.Items = append(data.Items, []any{d.Weekday() != time.Saturday && d.Weekday() != time.Sunday, d.Format("20060102")})
	}
	return data
}

func TestIntradayCalendarFallback(t *testing.T) {
	db := quoteDB(t)
	const end = "2025-12-28"
	quoteSeed(t, db, "2025-12-26", end)
	now := quoteDay("2025-12-29")
	chart := NewStockChart(db, "")
	fetch := func() error { _, err := chart.IntradaySessions(t.Context(), "600693", end, now); return err }
	if !errors.Is(fetch(), ErrCalendarUnavailable) {
		t.Fatal("invented missing dates without a provider")
	}
	var calls, charges atomic.Int32
	chart = NewStockChart(db, "fixture")
	quoteClient(t, &chart, func(ctx context.Context) error { charges.Add(1); return nil }, func(req *http.Request) (*http.Response, error) {
		var p tushare.Request
		if json.NewDecoder(req.Body).Decode(&p) != nil || p.APIName != "trade_cal" || p.Params["exchange"] != "SSE" || p.Params["end_date"] != "20251228" || p.Params["start_date"] != "20251128" {
			t.Errorf("unexpected call %+v", p)
		}
		data := calendarBatch()
		if calls.Add(1) == 1 {
			data.Items[len(data.Items)-1][0] = true
		}
		b, _ := json.Marshal(tushare.Response{Data: data})
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(string(b)))}, nil
	})
	if !errors.Is(fetch(), ErrCalendarUnavailable) || calls.Load() != 1 {
		t.Fatal("calendar conflict ignored or retried", calls.Load())
	}
	var wg sync.WaitGroup
	for i := 0; i < 3; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := fetch(); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	if err := fetch(); err != nil || calls.Load() != 2 || charges.Load() != 2 {
		t.Fatal("expected one additional call then cache", err, calls.Load(), charges.Load())
	}
	quoteExec(t, db, `UPDATE market_ingest.session SET is_open=true WHERE source='daoshare' AND trade_date='2025-12-28'`)
	if !errors.Is(fetch(), ErrCalendarUnavailable) || calls.Load() != 2 {
		t.Fatal("ignored conflict on cache hit")
	}
}

func TestIntradayCalendarValidation(t *testing.T) {
	for _, bad := range []func(*tushare.ResponseData){
		func(d *tushare.ResponseData) { d.HasMore = true },
		func(d *tushare.ResponseData) { d.Items = d.Items[1:] },
		func(d *tushare.ResponseData) { d.Items[0] = d.Items[1] },
		func(d *tushare.ResponseData) { d.Items[0][0] = "unknown" },
		func(d *tushare.ResponseData) { d.Items[0][1] = "20251127" },
	} {
		d := calendarBatch()
		bad(&d)
		if _, err := parseCalendar(d, quoteDay("2025-11-28"), quoteDay("2025-12-28")); !errors.Is(err, ErrCalendarUnavailable) {
			t.Fatal("accepted incomplete calendar")
		}
	}
}
