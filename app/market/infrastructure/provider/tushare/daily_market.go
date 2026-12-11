package tushare

import (
	"context"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/agoXQ/QuantLab/app/market/domain/marketbar"
	"github.com/agoXQ/QuantLab/app/market/domain/valueobject"
)

// FetchDailyMarket fetches raw prices and mandatory adjustment factors for a
// complete trading date. Unlike interactive queries, ingestion fails closed.
func (p *Provider) FetchDailyMarket(ctx context.Context, date time.Time) ([]*marketbar.MarketBar, error) {
	return p.fetchDailyMarket(ctx, date, true)
}

// FetchRawDailyMarket uses only daily, available to basic accounts. Zero
// AdjFactor means unavailable; it must never be interpreted as a factor of one.
func (p *Provider) FetchRawDailyMarket(ctx context.Context, date time.Time) ([]*marketbar.MarketBar, error) {
	return p.fetchDailyMarket(ctx, date, false)
}

// IsNoTradeDaily identifies suspended or otherwise inactive placeholder rows.
// The provider supplies a reference close even though no candle traded.
func IsNoTradeDaily(row map[string]any) bool {
	close, ok := row["close"].(float64)
	if !ok || close <= 0 || math.IsInf(close, 0) || math.IsNaN(close) {
		return false
	}
	for _, field := range []string{"open", "high", "low", "vol", "amount"} {
		value, ok := row[field].(float64)
		if !ok || value != 0 {
			return false
		}
	}
	return true
}

func (p *Provider) fetchDailyMarket(ctx context.Context, date time.Time, adjusted bool) ([]*marketbar.MarketBar, error) {
	daily, err := p.dailyPages(ctx, "daily", date, "ts_code,trade_date,open,high,low,close,vol,amount")
	if err != nil {
		return nil, err
	}
	adj := map[string]float64{}
	if adjusted {
		factors, err := p.dailyPages(ctx, "adj_factor", date, "ts_code,trade_date,adj_factor")
		if err != nil {
			return nil, err
		}
		for _, row := range factors {
			f, ok := row["adj_factor"].(float64)
			code, _ := row["ts_code"].(string)
			if !ok || f <= 0 || math.IsNaN(f) || math.IsInf(f, 0) || code == "" {
				return nil, fmt.Errorf("invalid adjustment factor on %s", date.Format("20060102"))
			}
			adj[code] = f
		}
	}
	out := make([]*marketbar.MarketBar, 0, len(daily))
	seen := map[string]bool{}
	for _, row := range daily {
		code, _ := row["ts_code"].(string)
		if code == "" || seen[code] {
			return nil, fmt.Errorf("empty or duplicate daily code %q", code)
		}
		seen[code] = true
		if IsNoTradeDaily(row) {
			continue
		}
		factor, ok := adj[code]
		if adjusted && !ok {
			return nil, fmt.Errorf("missing adjustment factor for %s", code)
		}
		nums := map[string]float64{}
		for _, name := range []string{"open", "high", "low", "close", "vol", "amount"} {
			n, ok := row[name].(float64)
			if !ok || n < 0 || math.IsNaN(n) || math.IsInf(n, 0) {
				return nil, fmt.Errorf("invalid %s for %s", name, code)
			}
			nums[name] = n
		}
		if nums["close"] <= 0 || nums["low"] > nums["high"] || nums["open"] < nums["low"] || nums["open"] > nums["high"] || nums["close"] < nums["low"] || nums["close"] > nums["high"] {
			return nil, fmt.Errorf("invalid OHLC for %s", code)
		}
		out = append(out, &marketbar.MarketBar{StockCode: stripSuffix(code), TradeDate: date, Period: valueobject.PeriodDay, Open: nums["open"], High: nums["high"], Low: nums["low"], Close: nums["close"], Volume: int64(math.Round(nums["vol"] * 100)), Amount: nums["amount"] * 1000, AdjFactor: factor})
	}
	if adjusted && len(out) == 0 {
		return nil, fmt.Errorf("no daily bars for open date %s; data may not be published", date.Format("20060102"))
	}
	return out, nil
}

func (p *Provider) dailyPages(ctx context.Context, api string, date time.Time, fields string) ([]map[string]any, error) {
	const limit = 5000
	var out []map[string]any
	seen := map[string]bool{}
	for offset := 0; offset < 100000; {
		resp, err := p.client.Call(ctx, api, map[string]any{"trade_date": date.Format("20060102"), "limit": limit, "offset": offset}, fields)
		if err != nil {
			return nil, err
		}
		if len(resp.Data.Items) == 0 && !resp.Data.HasMore {
			return out, nil
		}
		indices := map[string]int{}
		for _, name := range strings.Split(fields, ",") {
			i := resp.Data.Index(name)
			if i < 0 {
				return nil, fmt.Errorf("%s missing field %s", api, name)
			}
			indices[name] = i
		}
		for _, row := range resp.Data.Items {
			item := map[string]any{}
			for name, i := range indices {
				if i >= len(row) {
					return nil, fmt.Errorf("%s short response row", api)
				}
				item[name] = row[i]
			}
			if item["trade_date"] != date.Format("20060102") {
				return nil, fmt.Errorf("%s returned wrong trade date", api)
			}
			code, ok := item["ts_code"].(string)
			if !ok || code == "" || seen[code] {
				return nil, fmt.Errorf("%s duplicate/invalid code; pagination may be ignored", api)
			}
			seen[code] = true
			out = append(out, item)
		}
		if len(resp.Data.Items) < limit && !resp.Data.HasMore {
			return out, nil
		}
		if len(resp.Data.Items) == 0 {
			return nil, fmt.Errorf("%s has_more without rows", api)
		}
		offset += len(resp.Data.Items)
	}
	return nil, fmt.Errorf("%s pagination limit exceeded", api)
}

// FetchDailyFactors returns validated factors independently of daily prices.
func (p *Provider) FetchDailyFactors(ctx context.Context, date time.Time) (map[string]float64, error) {
	rows, err := p.dailyPages(ctx, "adj_factor", date, "ts_code,trade_date,adj_factor")
	if err != nil {
		return nil, err
	}
	out := map[string]float64{}
	for _, row := range rows {
		value, ok := row["adj_factor"].(float64)
		code, _ := row["ts_code"].(string)
		if !ok || value <= 0 || math.IsNaN(value) || math.IsInf(value, 0) || code == "" {
			return nil, fmt.Errorf("invalid adjustment factor")
		}
		out[stripSuffix(code)] = value
	}
	return out, nil
}
