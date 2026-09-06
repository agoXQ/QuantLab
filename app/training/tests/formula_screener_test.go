package tests

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"testing"
	"time"

	infraFormula "github.com/agoXQ/QuantLab/app/training/infrastructure/formula"
	infraMarket "github.com/agoXQ/QuantLab/app/training/infrastructure/marketdata"
)

func TestHTTPScreenerScreen(t *testing.T) {
	client := &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		if req.URL.Path != "/api/v1/formula/screen" {
			t.Fatalf("path = %s", req.URL.Path)
		}
		var payload map[string]any
		if err := json.NewDecoder(req.Body).Decode(&payload); err != nil {
			t.Fatalf("decode request body: %v", err)
		}
		if payload["formula"] != "C > 0" {
			t.Fatalf("formula = %v", payload["formula"])
		}
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     make(http.Header),
			Body: io.NopCloser(bytes.NewBufferString(`{
				"items": [
					{"stock_code": "000001", "stock_name": "平安银行", "exchange": "SZSE", "selected": true},
					{"stock_code": "000002", "stock_name": "万科A", "exchange": "SZSE", "selected": false}
				]
			}`)),
		}, nil
	})}

	screener := infraFormula.NewHTTPScreener("http://formula.local", client)
	items, err := screener.Screen(context.Background(), infraMarket.ScreenRequest{
		Formula:  "C > 0",
		AsOfDate: time.Date(2026, 6, 27, 0, 0, 0, 0, time.UTC),
		Market:   "CN_A",
		Exchange: "SZSE",
		Limit:    10,
	})
	if err != nil {
		t.Fatalf("Screen() error = %v", err)
	}
	if len(items) != 1 || items[0].StockCode != "000001" {
		t.Fatalf("items = %#v", items)
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }
