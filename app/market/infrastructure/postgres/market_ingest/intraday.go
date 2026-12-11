package marketingest

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/agoXQ/QuantLab/app/market/infrastructure/provider/tushare"
)

var ErrIntradayNotConfigured = errors.New("intraday provider unavailable")

type minutePoint struct {
	Time   string  `json:"time"`
	Price  float64 `json:"price"`
	Volume float64 `json:"volume"`
	Amount float64 `json:"amount"`
}

type intradayResult struct {
	Code          string        `json:"code"`
	Date          string        `json:"date"`
	PreviousClose *float64      `json:"pre_close"`
	Items         []minutePoint `json:"items"`
}

func (c StockChart) Intraday(ctx context.Context, code, date string) (json.RawMessage, error) {
	if c.provider == nil {
		return nil, ErrIntradayNotConfigured
	}
	bare, _, _ := strings.Cut(code, ".")
	var symbol string
	var previous sql.NullFloat64
	err := c.dashboard.DB.QueryRowContext(ctx, `
  WITH candidates AS (
   SELECT ts_code, list_date, 0 AS priority
   FROM market_ingest.security_reference
   WHERE source='daoshare' AND dataset='stock_basic'
    AND ts_code IN ($1||'.SH',$1||'.SZ',$1||'.BJ') AND (list_date IS NULL OR list_date<=$2::date)
   UNION ALL
   SELECT stock_code||'.'||CASE exchange WHEN 'SSE' THEN 'SH' WHEN 'SZSE' THEN 'SZ' WHEN 'BSE' THEN 'BJ' END,
    listing_date, 1 FROM public.security
   WHERE stock_code=$1 AND asset_type='STOCK' AND exchange IN ('SSE','SZSE','BSE')
    AND (listing_date IS NULL OR listing_date<=$2::date)
  )
  SELECT s.ts_code,p.pre_close FROM candidates s LEFT JOIN market_ingest.daily_price p
   ON p.source='daoshare' AND p.dataset='daily' AND p.ts_code=s.ts_code AND p.trade_date=$2::date
  WHERE ($3=$1 OR s.ts_code=$3)
  ORDER BY s.priority,s.list_date DESC NULLS LAST,s.ts_code LIMIT 1`, bare, date, code).Scan(&symbol, &previous)
	if err != nil {
		return nil, err
	}
	if !validChartSymbol(symbol) {
		return nil, sql.ErrNoRows
	}
	value, err := c.cache.Take("intraday/"+symbol+"/"+date, func() (any, error) {
		requestCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		return c.fetchMinutes(requestCtx, symbol, date)
	})
	if err != nil {
		return nil, err
	}
	result := intradayResult{Code: symbol, Date: date, Items: value.([]minutePoint)}
	if previous.Valid && previous.Float64 > 0 {
		result.PreviousClose = &previous.Float64
	}
	return json.Marshal(result)
}

func (c StockChart) fetchMinutes(ctx context.Context, symbol, date string) ([]minutePoint, error) {
	response, err := c.provider.Call(ctx, "stk_mins", map[string]any{
		"ts_code": symbol, "freq": "1min", "start_date": date + " 09:15:00", "end_date": date + " 15:00:00",
	}, "ts_code,trade_time,close,vol,amount")
	if err != nil {
		return nil, err
	}
	return parseMinutes(response.Data, symbol, date)
}

func parseMinutes(data tushare.ResponseData, symbol, date string) ([]minutePoint, error) {
	if data.HasMore || len(data.Items) > 360 {
		return nil, fmt.Errorf("invalid minute batch size")
	}
	items := make([]minutePoint, 0, len(data.Items))
	if len(data.Items) == 0 {
		return items, nil
	}
	code, timeIndex, closeIndex := data.Index("ts_code"), data.Index("trade_time"), data.Index("close")
	vol, amount := data.Index("vol"), data.Index("amount")
	if min(code, timeIndex, closeIndex, vol, amount) < 0 {
		return nil, fmt.Errorf("missing minute batch columns")
	}
	seen := make(map[string]bool, len(data.Items))
	for _, row := range data.Items {
		if len(row) <= max(code, timeIndex, closeIndex, vol, amount) {
			return nil, fmt.Errorf("short minute row")
		}
		raw, _ := row[timeIndex].(string)
		when, err := time.Parse(time.DateTime, raw)
		if err != nil || when.Format(time.DateOnly) != date || when.Second() != 0 || row[code] != symbol {
			return nil, fmt.Errorf("unexpected minute quote")
		}
		minute := when.Format("15:04")
		if minute < "09:15" || (minute > "11:30" && minute < "13:00") || minute > "15:00" || seen[minute] {
			return nil, fmt.Errorf("invalid or duplicate trading minute")
		}
		price, priceOK := row[closeIndex].(float64)
		volume, volumeOK := row[vol].(float64)
		turnover, amountOK := row[amount].(float64)
		if !priceOK || !volumeOK || !amountOK || price <= 0 || volume < 0 || turnover < 0 ||
			math.IsNaN(price) || math.IsNaN(volume) || math.IsNaN(turnover) ||
			math.IsInf(price, 0) || math.IsInf(volume, 0) || math.IsInf(turnover, 0) {
			return nil, fmt.Errorf("invalid minute values")
		}
		seen[minute] = true
		items = append(items, minutePoint{Time: minute, Price: price, Volume: volume, Amount: turnover})
	}
	sort.Slice(items, func(i, j int) bool { return items[i].Time < items[j].Time })
	return items, nil
}
