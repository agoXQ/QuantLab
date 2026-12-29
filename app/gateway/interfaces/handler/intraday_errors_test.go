package handler

import (
	"encoding/json"
	"strings"
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestIntradayFailuresHTTP(t *testing.T) {
	q := &quoteConn{result: map[string]any{"code": "600693.SH", "date": "2026-12-28", "pre_close": nil, "items": []any{}}}
	get := quoteAPI(q)
	const path = "quotes/600693/intraday?date=2026-12-28"
	if w := get(path); w.Code != 200 || !strings.Contains(w.Body.String(), `"items":[]`) || !strings.Contains(w.Body.String(), `"pre_close":null`) {
		t.Fatal(w.Code, w.Body.String())
	}
	for _, tc := range []struct {
		err    error
		http   int
		reason string
	}{
		{quoteStatus(codes.ResourceExhausted, "market.quantlab", "CHART_RATE_LIMITED"), 429, "CHART_RATE_LIMITED"},
		{quoteStatus(codes.ResourceExhausted, "market.quantlab", "CHART_BUDGET_EXHAUSTED"), 429, "CHART_BUDGET_EXHAUSTED"},
		{quoteStatus(codes.ResourceExhausted, "other", "CHART_RATE_LIMITED"), 429, ""},
		{quoteStatus(codes.ResourceExhausted, "market.quantlab", "UNKNOWN"), 429, ""},
		{quoteStatus(codes.ResourceExhausted, "market.quantlab", "SERIES_CHANGED"), 429, ""},
		{status.Error(codes.ResourceExhausted, "旧服务"), 429, ""},
		{status.Error(codes.PermissionDenied, "无权限"), 403, ""},
		{status.Error(codes.DeadlineExceeded, "超时"), 504, ""},
		{status.Error(codes.Unavailable, "故障"), 503, ""},
	} {
		q.err = tc.err
		w := get(path)
		var result struct {
			Code   int
			Reason string
		}
		if json.Unmarshal(w.Body.Bytes(), &result) != nil || w.Code != tc.http || (tc.http == 429 && result.Code != 20004) || result.Reason != tc.reason {
			t.Errorf("want HTTP %d reason %q, got %d %s", tc.http, tc.reason, w.Code, w.Body.String())
		}
	}
}
