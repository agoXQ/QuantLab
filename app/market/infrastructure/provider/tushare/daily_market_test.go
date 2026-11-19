package tushare

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestDailyMarketStrictValidation(t *testing.T) {
	for _, mode := range []string{"ok", "missing_factor", "factor_error", "wrong_date", "short_row", "missing_field", "empty", "fractional_volume"} {
		t.Run(mode, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var req Request
				if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
					t.Error(err)
					return
				}
				data := ResponseData{Fields: []string{"ts_code", "trade_date", "open", "high", "low", "close", "vol", "amount"}, Items: [][]any{{"600000.SH", "20261113", 10.0, 12.0, 9.0, 11.0, 1.25, 2.5}}}
				if req.APIName == "daily" {
					switch mode {
					case "wrong_date":
						data.Items[0][1] = "20261112"
					case "short_row":
						data.Items[0] = []any{"600000.SH"}
					case "missing_field":
						data.Fields[2] = "unknown"
					case "empty":
						data.Items = nil
					}
				}
				if req.APIName == "adj_factor" {
					if mode == "factor_error" {
						json.NewEncoder(w).Encode(Response{Code: 2002, Msg: "no permission"})
						return
					}
					data = ResponseData{Fields: []string{"ts_code", "trade_date", "adj_factor"}, Items: [][]any{{"600000.SH", "20261113", 2.0}}}
					if mode == "missing_factor" {
						data.Items = nil
					}
				}
				json.NewEncoder(w).Encode(Response{Data: data})
			}))
			defer server.Close()
			c, _ := NewClient("test", WithEndpoint(server.URL))
			d, _ := time.Parse("20060102", "20261113")
			bars, err := NewProvider(c).FetchDailyMarket(context.Background(), d)
			if mode == "ok" || mode == "fractional_volume" {
				if err != nil {
					t.Fatal(err)
				}
				b := bars[0]
				if b.StockCode != "600000" || b.Volume != 125 || b.Amount != 2500 || b.AdjFactor != 2 || b.Close != 11 {
					t.Fatal(b)
				}
			} else if err == nil {
				t.Fatal("expected fail-closed validation")
			}
		})
	}
}
func TestDailyPagination(t *testing.T) {
	calls := 0
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req Request
		json.NewDecoder(r.Body).Decode(&req)
		calls++
		offset := req.Params["offset"].(float64)
		data := ResponseData{Fields: []string{"ts_code", "trade_date", "adj_factor"}}
		if offset == 0 {
			data.Items = [][]any{{"600000.SH", "20261113", 1.0}}
			data.HasMore = true
		} else {
			data.Items = [][]any{{"000001.SZ", "20261113", 2.0}}
		}
		json.NewEncoder(w).Encode(Response{Data: data})
	}))
	defer s.Close()
	c, _ := NewClient("test", WithEndpoint(s.URL))
	d, _ := time.Parse("20060102", "20261113")
	rows, err := NewProvider(c).dailyPages(context.Background(), "adj_factor", d, "ts_code,trade_date,adj_factor")
	if err != nil || len(rows) != 2 || calls != 2 {
		t.Fatal(rows, err, calls)
	}
}
func TestRequestIntervalCancellation(t *testing.T) {
	c, _ := NewClient("test", WithRequestInterval(time.Hour))
	c.lastCall = time.Now()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := c.Call(ctx, "daily", nil, ""); err != context.Canceled {
		t.Fatal(err)
	}
}

func TestMasterIncludesLifecycleStatuses(t *testing.T) {
	var statuses []string
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req Request
		json.NewDecoder(r.Body).Decode(&req)
		status := req.Params["list_status"].(string)
		statuses = append(statuses, status)
		symbol := "600000"
		delist := ""
		if status == "D" {
			symbol = "600001"
			delist = "20200101"
		}
		if status == "P" {
			symbol = "600002"
		}
		json.NewEncoder(w).Encode(Response{Data: ResponseData{Fields: []string{"ts_code", "symbol", "name", "exchange", "industry", "list_date", "delist_date", "market"}, Items: [][]any{{symbol + ".SH", symbol, "测试", "SSE", "银行", "20000101", delist, "主板"}}}})
	}))
	defer s.Close()
	c, _ := NewClient("test", WithEndpoint(s.URL), WithAPIRequestInterval("stock_basic", time.Millisecond))
	secs, err := NewProvider(c).FetchSecurities(context.Background(), "CN")
	if err != nil || len(secs) != 3 || len(statuses) != 3 {
		t.Fatal(secs, statuses, err)
	}
	if secs[0].Status != "LISTED" || secs[1].Status != "DELISTED" || secs[2].Status != "SUSPENDED" {
		t.Fatal("incorrect lifecycle mapping")
	}
}

func TestAPIIntervalCancellation(t *testing.T) {
	c, _ := NewClient("test", WithAPIRequestInterval("stock_basic", time.Hour))
	c.apiLastCall = map[string]time.Time{"stock_basic": time.Now()}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := c.Call(ctx, "stock_basic", nil, ""); err != context.Canceled {
		t.Fatal(err)
	}
}

func TestRawDailyDoesNotCallRestrictedAPIs(t *testing.T) {
	for _, empty := range []bool{false, true} {
		t.Run(fmt.Sprint(empty), func(t *testing.T) {
			calls := 0
			s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var req Request
				json.NewDecoder(r.Body).Decode(&req)
				if req.APIName != "daily" {
					t.Errorf("restricted API called: %s", req.APIName)
				}
				calls++
				data := ResponseData{Fields: []string{"ts_code", "trade_date", "open", "high", "low", "close", "vol", "amount"}}
				if !empty {
					data.Items = [][]any{{"600000.SH", "20261113", 10.0, 12.0, 9.0, 11.0, 1.25, 2.5}}
				}
				json.NewEncoder(w).Encode(Response{Data: data})
			}))
			defer s.Close()
			c, _ := NewClient("test", WithEndpoint(s.URL))
			d, _ := time.Parse("20060102", "20261113")
			bars, err := NewProvider(c).FetchRawDailyMarket(context.Background(), d)
			if err != nil || calls != 1 {
				t.Fatal(calls, err)
			}
			if !empty && (len(bars) != 1 || bars[0].AdjFactor != 0 || bars[0].Volume != 125) {
				t.Fatal(bars)
			}
			if empty && len(bars) != 0 {
				t.Fatal("expected empty date")
			}
		})
	}
}

func TestRequestBudgetStopsHTTP(t *testing.T) {
	calls := 0
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { calls++ }))
	defer s.Close()
	exhausted := errors.New("budget exhausted")
	c, _ := NewClient("test", WithEndpoint(s.URL), WithBeforeRequest(func(context.Context) error { return exhausted }))
	if _, err := c.Call(context.Background(), "daily", nil, ""); !errors.Is(err, exhausted) || calls != 0 {
		t.Fatal(err, calls)
	}
}

func TestIndependentFactorFetch(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req Request
		json.NewDecoder(r.Body).Decode(&req)
		if req.APIName != "adj_factor" {
			t.Errorf("unexpected API %s", req.APIName)
		}
		json.NewEncoder(w).Encode(Response{Data: ResponseData{Fields: []string{"ts_code", "trade_date", "adj_factor"}, Items: [][]any{{"600000.SH", "20261119", 2.5}}}})
	}))
	defer s.Close()
	c, _ := NewClient("test", WithEndpoint(s.URL))
	date, _ := time.Parse("20060102", "20261119")
	factors, err := NewProvider(c).FetchDailyFactors(context.Background(), date)
	if err != nil || factors["600000"] != 2.5 {
		t.Fatal(factors, err)
	}
}
