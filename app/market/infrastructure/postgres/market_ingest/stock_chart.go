package marketingest

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/agoXQ/QuantLab/app/market/infrastructure/provider/tushare"
	"github.com/zeromicro/go-zero/core/collection"
)

type StockChart struct {
	dashboard Dashboard
	provider  *tushare.Client
	cache     *collection.Cache
}

func NewStockChart(db *sql.DB, key string) StockChart {
	chart := StockChart{dashboard: Dashboard{DB: db}}
	if db == nil || key == "" {
		return chart
	}
	cache, err := collection.NewCache(30*time.Minute, collection.WithLimit(256))
	if err != nil {
		return chart
	}
	chart.cache = cache
	chart.provider, _ = tushare.NewClient(key, tushare.WithEndpoint("https://teajoin.com"),
		tushare.WithHTTPClient(&http.Client{Timeout: 4 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}),
		tushare.WithRequestInterval(350*time.Millisecond),
		// Keep interactive reads within the headroom left by the daily loader (7,800).
		tushare.WithBeforeRequest(func(ctx context.Context) error { return reserveBudget(ctx, db, "daoshare-chart", 200) }))
	return chart
}

type chartHistory struct {
	Version    string `json:"version,omitempty"`
	ChartReady bool   `json:"chart_ready"`
	Source     string `json:"source"`
	Instrument *struct {
		Code string `json:"code"`
		Name string `json:"name"`
	} `json:"instrument"`
	Items []json.RawMessage `json:"items"`
}

func (c StockChart) History(ctx context.Context, code, start, end string, limit int32) (json.RawMessage, error) {
	now := time.Now().In(time.FixedZone("Asia/Shanghai", 8*60*60))
	if now.Hour() < 19 {
		now = now.AddDate(0, 0, -1)
	}
	if end == "" || end > now.Format(time.DateOnly) {
		end = now.Format(time.DateOnly)
	}
	endDay, err := time.Parse(time.DateOnly, end)
	if err != nil {
		return nil, err
	}
	earliest := endDay.AddDate(0, 0, -max(180, int(limit)*3)).Format(time.DateOnly)
	start = max(start, earliest)

	// A stock can suspend trading. Use completed whole-market dates to distinguish
	// suspension from a gap left by the ongoing market data backfill.
	var coveredFrom string
	err = c.dashboard.DB.QueryRowContext(ctx, `
  SELECT coalesce(to_char(max(s.trade_date)+1,'YYYY-MM-DD'),$1::text)
  FROM market_ingest.session s
  WHERE s.source='daoshare' AND s.is_open AND s.trade_date BETWEEN $1::text::date AND $2::date
    AND NOT EXISTS (SELECT 1 FROM market_ingest.market_overview o
      WHERE o.source=s.source AND o.trade_date=s.trade_date)`, start, end).Scan(&coveredFrom)
	if err != nil {
		return nil, err
	}
	staged, err := c.dashboard.History(ctx, code, coveredFrom, end, limit, false)
	if err != nil {
		return nil, err
	}
	var local chartHistory
	if err := json.Unmarshal(staged, &local); err != nil {
		return nil, err
	}
	local.ChartReady = true
	if c.provider == nil || local.Instrument == nil || !validChartSymbol(local.Instrument.Code) || len(local.Items) >= int(limit) {
		return json.Marshal(local)
	}

	symbol := local.Instrument.Code
	cacheKey := strings.Join([]string{symbol, start, end, strconv.Itoa(int(limit)), local.Version}, "/")
	value, err := c.cache.Take(cacheKey, func() (any, error) {
		fetchCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		return c.remote(fetchCtx, local, start, end, limit)
	})
	if err != nil {
		return json.Marshal(local)
	}
	if remote := value.(chartHistory); len(remote.Items) >= len(local.Items) && lastChartDate(remote) != "" && lastChartDate(remote) >= lastChartDate(local) {
		return json.Marshal(remote)
	}
	return json.Marshal(local)
}

func lastChartDate(history chartHistory) string {
	if len(history.Items) == 0 {
		return ""
	}
	var point struct {
		Date string `json:"trade_date"`
	}
	_ = json.Unmarshal(history.Items[len(history.Items)-1], &point)
	return point.Date
}

func validChartSymbol(symbol string) bool {
	code, exchange, hasExchange := strings.Cut(symbol, ".")
	if !hasExchange || len(code) != 6 || (exchange != "SH" && exchange != "SZ" && exchange != "BJ") {
		return false
	}
	for _, digit := range code {
		if digit < '0' || digit > '9' {
			return false
		}
	}
	return true
}

func (c StockChart) remote(ctx context.Context, local chartHistory, start, end string, limit int32) (chartHistory, error) {
	result := chartHistory{Version: local.Version, ChartReady: true, Source: "daoshare", Instrument: local.Instrument, Items: []json.RawMessage{}}
	symbol := local.Instrument.Code
	response, err := c.provider.Call(ctx, "daily", map[string]any{
		"ts_code": symbol, "start_date": strings.ReplaceAll(start, "-", ""), "end_date": strings.ReplaceAll(end, "-", ""),
	}, "ts_code,trade_date,open,high,low,close,pre_close,pct_chg,vol,amount")
	if err != nil {
		return result, err
	}
	index := response.Data.Index
	points := make(map[string]json.RawMessage, len(response.Data.Items))
	dates := make([]string, 0, len(response.Data.Items))
	for _, row := range response.Data.Items {
		raw, _ := row[index("trade_date")].(string)
		when, err := time.Parse("20060102", raw)
		date := when.Format(time.DateOnly)
		if err != nil || row[index("ts_code")] != symbol || date < start || date > end || points[date] != nil {
			return result, fmt.Errorf("unexpected stock chart row")
		}
		scaled := func(field string, unit float64) any {
			if v, ok := row[index(field)].(float64); ok {
				return v * unit
			}
			return nil
		}
		point, err := json.Marshal(map[string]any{
			"code": symbol, "trade_date": date, "open": row[index("open")], "high": row[index("high")],
			"low": row[index("low")], "close": row[index("close")], "pre_close": row[index("pre_close")],
			"pct_chg": row[index("pct_chg")], "volume": scaled("vol", 100), "amount": scaled("amount", 1000),
		})
		if err != nil {
			return result, err
		}
		dates = append(dates, date)
		points[date] = point
	}
	sort.Strings(dates)
	for _, date := range dates[max(0, len(dates)-int(limit)):] {
		result.Items = append(result.Items, points[date])
	}
	return result, nil
}
