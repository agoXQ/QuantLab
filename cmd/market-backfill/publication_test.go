package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"

	marketingest "github.com/agoXQ/QuantLab/app/market/infrastructure/postgres/market_ingest"
	"github.com/agoXQ/QuantLab/app/market/infrastructure/provider/tushare"
)

type fixtureTransport func(*http.Request) (*http.Response, error)

func (f fixtureTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestDailyPagesDoNotReturnPartialResultsWhenBudgetStops(t *testing.T) {
	for _, tc := range []struct {
		name      string
		budget    int
		wantError error
		emptyMore bool
	}{
		{"complete", 2, nil, false},
		{"interrupted", 1, marketingest.ErrBudget, false},
		{"malformed empty page", 2, nil, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var offsets []int
			calls := 0
			client, err := tushare.NewClient("fixture", tushare.WithBeforeRequest(func(context.Context) error {
				if calls == tc.budget {
					return marketingest.ErrBudget
				}
				calls++
				return nil
			}), tushare.WithHTTPClient(&http.Client{Transport: fixtureTransport(func(r *http.Request) (*http.Response, error) {
				var input tushare.Request
				if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
					return nil, err
				}
				offset, ok := input.Params["offset"].(float64)
				if !ok {
					t.Fatal("missing pagination offset")
				}
				offsets = append(offsets, int(offset))
				data := tushare.ResponseData{Fields: []string{"ts_code"}}
				if offset == 0 {
					data.Items, data.HasMore = [][]any{{"000001.SZ"}}, true
				} else if tc.emptyMore {
					data.HasMore = true
				} else {
					data.Items = [][]any{{"600000.SH"}}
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
			out, err := (source{client: client}).pages(context.Background(), "daily", "ts_code", map[string]any{},
				func(row map[string]any) (string, error) { return row["ts_code"].(string), nil })
			switch {
			case tc.wantError != nil:
				if !errors.Is(err, tc.wantError) || len(out) != 0 || !reflect.DeepEqual(offsets, []int{0}) {
					t.Fatalf("budget must suppress partial results: %v %v offsets=%v", out, err, offsets)
				}
			case tc.emptyMore:
				if err == nil || !strings.Contains(err.Error(), "empty page") || len(out) != 0 {
					t.Fatalf("empty continuation must fail: %v %v", out, err)
				}
			default:
				if err != nil || len(out) != 2 || !reflect.DeepEqual(offsets, []int{0, 1}) {
					t.Fatalf("pagination did not collect both rows: %v %v offsets=%v", out, err, offsets)
				}
			}
		})
	}
}

func TestNameHistoryFetchesOnlyValidatedAnnouncementPages(t *testing.T) {
	from, _ := time.Parse(time.DateOnly, "2025-02-01")
	to := from.AddDate(0, 0, 7)
	for _, tc := range []struct {
		name      string
		secondAnn string
		budget    int
		wantError string
	}{
		{"two complete pages", "20250204", 2, ""},
		{"budget between pages", "20250204", 1, "budget exhausted"},
		{"unexpected announcement", "20250211", 2, "outside its requested range"},
		{"valid no announcements", "", 2, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var offsets []int
			client, err := tushare.NewClient("fixture", tushare.WithBeforeRequest(func(context.Context) error {
				if len(offsets) >= tc.budget {
					return marketingest.ErrBudget
				}
				return nil
			}), tushare.WithHTTPClient(&http.Client{Transport: fixtureTransport(func(r *http.Request) (*http.Response, error) {
				var req tushare.Request
				if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
					return nil, err
				}
				if req.APIName != "namechange" || req.Params["start_date"] != "20250201" || req.Params["end_date"] != "20250208" {
					t.Fatalf("unexpected announcement range: %+v", req.Params)
				}
				offset := int(req.Params["offset"].(float64))
				offsets = append(offsets, offset)
				data := tushare.ResponseData{Fields: strings.Split(nameHistoryFields, ",")}
				if tc.secondAnn != "" {
					if offset == 0 {
						data.Items = [][]any{{"000001.SZ", "深市新名", "20250207", nil, "20250203", "改名"}}
						data.HasMore = true
					} else {
						data.Items = [][]any{
							{"000001.SH", "沪市旧名", "20250202", nil, tc.secondAnn, "其他"},
							{"000001.SH", "沪市旧名", "20250202", "20250205", tc.secondAnn, "改名"},
						}
					}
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
			got, err := (source{client: client}).nameHistory(context.Background(), from, to)
			if tc.wantError != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantError) || len(got) != 0 {
					t.Fatalf("failed fetch made partial announcements available: %v (%v)", got, err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if tc.secondAnn == "" {
				if len(got) != 0 {
					t.Fatalf("empty range returned %v", got)
				}
				return
			}
			if !reflect.DeepEqual(offsets, []int{0, 1}) || len(got) != 2 ||
				got["2025-02-03"][0]["ts_code"] != "000001.SZ" || len(got["2025-02-04"]) != 1 || got["2025-02-04"][0]["end_date"] != "2025-02-05" || got["2025-02-04"][0]["change_reason"] != "其他、改名" {
				t.Fatalf("unexpected rows %v at offsets %v", got, offsets)
			}
		})
	}
}
