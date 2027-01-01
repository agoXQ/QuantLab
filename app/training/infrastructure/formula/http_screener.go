// Package formula adapts Formula Service HTTP screen endpoint for Training.
package formula

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	infraMarket "github.com/agoXQ/QuantLab/app/training/infrastructure/marketdata"
)

type HTTPScreener struct {
	baseURL string
	client  *http.Client
}

func NewHTTPScreener(baseURL string, client *http.Client) *HTTPScreener {
	return NewHTTPScreenerWithTimeout(baseURL, client, 0)
}

func NewHTTPScreenerWithTimeout(baseURL string, client *http.Client, timeout time.Duration) *HTTPScreener {
	baseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if baseURL == "" {
		return nil
	}
	if timeout <= 0 {
		timeout = 60 * time.Second
	}
	if client == nil {
		client = &http.Client{Timeout: timeout}
	} else if client.Timeout <= 0 {
		client.Timeout = timeout
	}
	return &HTTPScreener{baseURL: baseURL, client: client}
}

func (s *HTTPScreener) Screen(ctx context.Context, req infraMarket.ScreenRequest) ([]infraMarket.ScreenItem, error) {
	if s == nil || s.client == nil || s.baseURL == "" {
		return nil, fmt.Errorf("formula screener is not configured")
	}
	body := screenRequest{
		Formula: req.Formula, FormulaProfile: req.FormulaProfile,
		AsOfDate:     req.AsOfDate.Format("2006-01-02"),
		LookbackBars: 120,
		Limit:        req.Limit,
		UniverseFilter: universeFilter{
			Market:     normalizeFormulaMarket(req.Market),
			Exchange:   req.Exchange,
			AssetType:  "STOCK",
			Status:     "LISTED",
			StockCodes: req.StockCodes,
		},
	}
	payload, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, s.baseURL+"/api/v1/formula/screen", bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	resp, err := s.client.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("call formula screen: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("formula screen returned status %d", resp.StatusCode)
	}
	var out screenResponse
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, fmt.Errorf("decode formula screen response: %w", err)
	}
	if req.FormulaProfile != "" && req.FormulaProfile != out.FormulaProfile {
		return nil, fmt.Errorf("formula profile mismatch")
	}
	items := make([]infraMarket.ScreenItem, 0, len(out.Items))
	for _, item := range out.Items {
		if !item.Selected {
			continue
		}
		items = append(items, infraMarket.ScreenItem{StockCode: item.StockCode, StockName: item.StockName, Exchange: item.Exchange})
	}
	return items, nil
}

type screenRequest struct {
	FormulaProfile string         `json:"formula_profile,omitempty"`
	Formula        string         `json:"formula"`
	AsOfDate       string         `json:"as_of_date"`
	LookbackBars   int            `json:"lookback_bars"`
	Limit          int            `json:"limit"`
	UniverseFilter universeFilter `json:"universe_filter"`
}

type universeFilter struct {
	Market     string   `json:"market"`
	Exchange   string   `json:"exchange"`
	AssetType  string   `json:"asset_type"`
	Status     string   `json:"status"`
	StockCodes []string `json:"stock_codes,omitempty"`
}

type screenResponse struct {
	FormulaProfile string       `json:"formula_profile"`
	Items          []screenItem `json:"items"`
}

type screenItem struct {
	StockCode string `json:"stock_code"`
	StockName string `json:"stock_name"`
	Exchange  string `json:"exchange"`
	Selected  bool   `json:"selected"`
}

func normalizeFormulaMarket(raw string) string {
	market := strings.ToUpper(strings.TrimSpace(raw))
	if market == "CN_A" {
		return "CN"
	}
	return market
}
