package marketingest

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	domainErr "github.com/agoXQ/QuantLab/app/market/domain/errors"
	"github.com/agoXQ/QuantLab/app/market/infrastructure/provider/tushare"
)

func TestIntradayBudgetAndCache(t *testing.T) {
	db := quoteDB(t)
	const date = "2024-07-08"
	quoteSeed(t, db, date, date)
	quoteExec(t, db, `UPDATE market_ingest.daily_price SET pre_close=9 WHERE ts_code='600693.SH' AND source='daoshare' AND dataset='daily' AND trade_date='2024-07-08'`)
	chart := NewStockChart(db, "fixture")
	const source = "test-intraday-cache"
	quoteExec(t, db, `INSERT INTO market_ingest.request_budget(source,budget_date,calls)
  VALUES ($1,(now() AT TIME ZONE 'Asia/Shanghai')::date,199)
  ON CONFLICT(source,budget_date) DO UPDATE SET calls=199`, source)
	var calls int
	quoteClient(t, &chart, func(ctx context.Context) error { return reserveBudget(ctx, db, source, 200) }, func(req *http.Request) (*http.Response, error) {
		calls++
		var p tushare.Request
		if err := json.NewDecoder(req.Body).Decode(&p); err != nil || p.APIName != "stk_mins" || p.Params["ts_code"] != quoteSymbol {
			t.Fatal(p, err)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"code":0,"data":{"items":[]}}`))}, nil
	})
	for _, code := range []string{"600693", quoteSymbol} {
		b, err := chart.Intraday(t.Context(), code, date)
		var result intradayResult
		if err != nil || json.Unmarshal(b, &result) != nil || result.Items == nil || len(result.Items) != 0 || result.Code != quoteSymbol || result.Date != date || *result.PreviousClose != 9 {
			t.Fatal(result, err)
		}
	}
	if _, err := chart.Intraday(t.Context(), quoteSymbol, "2024-07-09"); !errors.Is(err, ErrBudget) {
		t.Fatal("quota ignored", err)
	}
	if calls != 1 {
		t.Fatal("charged cached or quota-rejected request", calls)
	}
}

func TestIntradayTransportTimeout(t *testing.T) {
	chart := StockChart{}
	quoteClient(t, &chart, nil, func(*http.Request) (*http.Response, error) { return nil, context.DeadlineExceeded })
	_, err := chart.fetchMinutes(t.Context(), quoteSymbol, "2024-07-08")
	if !errors.Is(err, context.DeadlineExceeded) || !errors.Is(err, domainErr.ErrProviderUnavailable) || strings.Contains(err.Error(), "https://") {
		t.Fatal(err)
	}
}
