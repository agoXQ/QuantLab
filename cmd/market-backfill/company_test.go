package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/agoXQ/QuantLab/app/market/infrastructure/provider/tushare"
)

func TestCompanyProviderContracts(t *testing.T) {
	var offsets []int
	client, err := tushare.NewClient("fixture", tushare.WithHTTPClient(&http.Client{Transport: fixtureTransport(func(r *http.Request) (*http.Response, error) {
		var req tushare.Request
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			return nil, err
		}
		data := tushare.ResponseData{Fields: strings.Split(req.Fields, ",")}
		switch req.APIName {
		case "disclosure_date":
			if req.Params["ts_code"] != "600000.SH" {
				t.Fatalf("disclosure query: %v", req.Params)
			}
			data.Items = [][]any{
				{"600000.SH", "20241231", "20250331", "20250418"},
				{"600000.SH", "20250331", "20250401", nil},
				{"600000.SH", "19940630", "19940629", "19940630"},
			}
		case "fina_mainbz":
			if req.Params["ts_code"] != "600000.SH" || req.Params["period"] != "20241231" {
				t.Fatalf("segments requested without confirmed actual disclosure: %v", req.Params)
			}
			if req.Params["type"] == "I" {
				offset := int(req.Params["offset"].(float64))
				offsets = append(offsets, offset)
				if offset == 0 {
					data.HasMore = true
					data.Items = [][]any{{"600000.SH", "20241231", "行业甲", 11, 5, 6, "CNY", "0"}}
				} else {
					data.Items = [][]any{{"600000.SH", "20241231", "行业乙", 3, nil, nil, "CNY", "0"}}
				}
			}
		case "dividend":
			if _, sent := req.Params["div_proc"]; sent {
				t.Fatalf("DaoShare rejects div_proc as a dividend request parameter: %v", req.Params)
			}
			switch req.Params["ex_date"] {
			case "20250418":
				data.Items = [][]any{
					{"600000.SH", "20241231", "预案", nil, nil, nil, nil, nil, "20250417", "20250418", nil},
					{"200726.SZ", "20241231", "实施", nil, nil, nil, 0.4, 0.5, "20250422", "20250418", "20250410"},
					{"201872.SZ", "20241231", "实施", nil, nil, nil, 0.4, 0.5, "20250422", "20250418", "20250410"},
					{"600000.SH", "20241231", "实施", nil, 0.2, 0.3, 0.4, 0.5, "20250417", "20250418", "20250410"},
					{"600000.SH", "20241231", "实施", nil, 0.2, 0.3, 0.4, 0.5, "20250417", "20250418", "20250409"},
				}
			case "20250422":
				data.Fields = nil // An untyped empty response must not become a complete empty date.
			case "20250424":
				data.Items = [][]any{
					{"600000.SH", "20241231", "实施", 0, 0, 0, 0.4, 0.4, "20250423", "20250424", "20250410"},
					{"600000.SH", "20241231", "实施", 0, 0, 0, 0.5, 0.5, "20250423", "20250424", "20250410"},
				}
			case "20250423":
				data.Items = [][]any{{"600000.SH", "20241231", "实施", 0, 0, 0, 0.4, nil, "20250422", "20250423", "20250410"}}
			}
		case "adj_factor":
			data.Items = [][]any{{"600000.SH", "20250418", 3.5}}
		default:
			t.Fatalf("unexpected API request %q", req.APIName)
		}
		raw, err := json.Marshal(tushare.Response{Data: data})
		if err != nil {
			return nil, err
		}
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(bytes.NewReader(raw))}, nil
	})}))
	if err != nil {
		t.Fatal(err)
	}
	provider := source{client: client}
	ctx := context.Background()
	first, _ := time.Parse(marketDate, "20241201")
	end, _ := time.Parse(marketDate, "20250418")
	disclosures, err := provider.disclosures(ctx, "600000.SH", first, end)
	if err != nil || len(disclosures) != 2 || !disclosures[0].Actual.IsZero() || !disclosures[1].Actual.Equal(end) {
		t.Fatalf("actual disclosure must be distinct from plan: %+v (%v)", disclosures, err)
	}
	segments, err := provider.companySegments(ctx, "600000.SH", disclosures[1])
	if err != nil || len(segments) != 2 || segments[1]["segment_type"] != "I" || !reflect.DeepEqual(offsets, []int{0, 1}) {
		t.Fatalf("paged business segments: %v %v offsets %v", segments, err, offsets)
	}
	events, err := provider.exDividends(ctx, end)
	if err != nil || len(events) != 1 || events[0]["stock_per_share"] != 0.5 || events[0]["cash_per_share"] != 0.5 || events[0]["imp_ann_date"] != "2025-04-09" {
		t.Fatalf("dividend units or status incorrect: %v (%v)", events, err)
	}
	if empty, err := provider.exDividends(ctx, end.AddDate(0, 0, 3)); err != nil || len(empty) != 0 {
		t.Fatalf("valid empty dividend day returned %v (%v)", empty, err)
	}
	merged, mergeErr := provider.onDay(ctx, "dividend_v2", end.AddDate(0, 0, 6))
	if mergeErr != nil || len(merged) != 1 || merged[0]["unresolved"] != true || merged[0]["cash_per_share"] != nil {
		t.Errorf("conflict must remain scoped to issuer: %v %v", merged, mergeErr)
	}
	for _, offset := range []int{4, 5, 6} {
		if empty, err := provider.exDividends(ctx, end.AddDate(0, 0, offset)); err == nil || len(empty) != 0 {
			t.Fatalf("invalid dividend response published on offset %d: %v (%v)", offset, empty, err)
		}
	}
	factors, err := provider.onDay(ctx, "adj_factor", end)
	if err != nil || len(factors) != 1 || factors[0]["adj_factor"] != 3.5 {
		t.Fatalf("unexpected daily adjustment factors: %v (%v)", factors, err)
	}
}

func TestEntitlementOrder(t *testing.T) {
	merge := func(values ...float64) map[string]any {
		events := map[string]map[string]any{}
		for _, v := range values {
			row := map[string]any{"ts_code": "000001.SZ", "record_date": "2024-06-18", "imp_ann_date": "2024-06-11", "stock_per_share": 0.0, "cash_per_share": v}
			mergeEntitlement(events, "000001.SZ", row, nil)
		}
		return events["000001.SZ"]
	}
	if !reflect.DeepEqual(merge(4.553, 2.24), merge(2.24, 4.553, 2.24)) {
		t.Error("unstable conflict on replay")
	}
	for _, cash := range []float64{0.03, 0.18, 4.553} {
		e := merge(cash, cash)
		if e["cash_per_share"] != cash || len(e["evidence"].([]map[string]any)) != 1 {
			t.Error("repeated entitlement", cash)
		}
	}
}

func TestSectorConflictingCategory(t *testing.T) {
	cl, err := tushare.NewClient("fixture", tushare.WithHTTPClient(&http.Client{Transport: fixtureTransport(func(r *http.Request) (*http.Response, error) {
		var req tushare.Request
		if e := json.NewDecoder(r.Body).Decode(&req); e != nil {
			return nil, e
		}
		data := tushare.ResponseData{Fields: strings.Split(req.Fields, ","), Items: [][]any{{"BK0989.DC", "20250627", "储能", req.Params["idx_type"], 123, 224}}}
		raw, e := json.Marshal(tushare.Response{Data: data})
		return &http.Response{StatusCode: 200, Body: io.NopCloser(bytes.NewReader(raw))}, e
	})}))
	if err != nil {
		t.Fatal(err)
	}
	day, _ := time.Parse(time.DateOnly, "2025-06-27")
	rows, e := (source{client: cl}).onDay(t.Context(), "dc_index", day)
	if e == nil || len(rows) != 0 {
		t.Fatal("conflicting sector identities accepted", rows, e)
	}
}
