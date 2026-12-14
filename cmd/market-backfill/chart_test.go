package main

import (
	"bytes"
	"context"
	"encoding/json"
	"github.com/agoXQ/QuantLab/app/market/infrastructure/provider/tushare"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestChartSources(t *testing.T) {
	for _, a := range []string{"top_list", "limit_list_d", "margin_detail", "cyq_perf"} {
		if _, e := parseDatasets(a); e != nil {
			t.Errorf("%s: %v", a, e)
		}
		if _, e := dailyKey(map[string]any{"ts_code": "000001.SZ", "trade_date": "20250606"}, a, "20250606", "20250606"); e == nil {
			t.Errorf("%s accepted incomplete row", a)
		}
	}
}
func TestChartEventPagination(t *testing.T) {
	client, err := tushare.NewClient("fixture", tushare.WithHTTPClient(&http.Client{Transport: fixtureTransport(func(r *http.Request) (*http.Response, error) {
		var req tushare.Request
		if e := json.NewDecoder(r.Body).Decode(&req); e != nil {
			t.Fatal(e)
		}
		row := []any{"000001.SZ", "20250606", "A", 50}
		data := tushare.ResponseData{Fields: strings.Split(req.Fields, ","), Items: [][]any{row}, HasMore: req.Params["offset"].(float64) == 0}
		if !data.HasMore {
			data.Items = append(data.Items, []any{"000001.SZ", "20250606", "B", 70})
		}
		raw, _ := json.Marshal(tushare.Response{Data: data})
		return &http.Response{StatusCode: 200, Body: io.NopCloser(bytes.NewReader(raw))}, nil
	})}))
	if err != nil {
		t.Fatal(err)
	}
	day, _ := time.Parse(marketDate, "20250606")
	rows, e := (source{client: client}).onDay(context.Background(), "top_list", day)
	if e != nil || len(rows) != 2 {
		t.Fatal("overlapping pages should keep both distinct reasons once", rows, e)
	}
}

func TestChartVendorOutliers(t *testing.T) {
	for _, tc := range []struct {
		api, field string
		value      float64
	}{{"cyq_perf", "winner_rate", 100.06}, {"margin_detail", "rzche", -1}} {
		row := map[string]any{"ts_code": "000001.SZ", "trade_date": "20261202"}
		for _, k := range strings.Split(dailyFields[tc.api], ",")[2:] {
			row[k] = float64(10)
		}
		row[tc.field] = tc.value
		_, e := dailyKey(row, tc.api, "20261202", "20261202")
		if e != nil || row[tc.field] != nil || row[strings.Split(dailyFields[tc.api], ",")[2]] != float64(10) {
			t.Errorf("%s must preserve valid metrics and suppress outlier: %v", tc.api, e)
		}
	}
}
func TestChartCatalogueRepeat(t *testing.T) {
	client, err := tushare.NewClient("fixture", tushare.WithHTTPClient(&http.Client{Transport: fixtureTransport(func(r *http.Request) (*http.Response, error) {
		var req tushare.Request
		if e := json.NewDecoder(r.Body).Decode(&req); e != nil {
			t.Fatal(e)
		}
		data := tushare.ResponseData{Fields: strings.Split(req.Fields, ",")}
		if req.Params["is_new"] == "Y" {
			row := []any{"801010.SI", "一级", "801011.SI", "二级", "801012.SI", "三级", "000001.SZ", "20250513", nil, "Y"}
			data.Items = [][]any{row, row}
		}
		raw, _ := json.Marshal(tushare.Response{Data: data})
		return &http.Response{StatusCode: 200, Body: io.NopCloser(bytes.NewReader(raw))}, nil
	})}))
	if err != nil {
		t.Fatal(err)
	}
	rows, err := (source{client: client}).industryCatalogue(context.Background())
	if err != nil || len(rows) != 1 {
		t.Fatal("expected one identical membership", err)
	}
}

func TestChartCatalogueConflict(t *testing.T) {
	client, e := tushare.NewClient("fixture", tushare.WithHTTPClient(&http.Client{Transport: fixtureTransport(func(r *http.Request) (*http.Response, error) {
		var req tushare.Request
		if e := json.NewDecoder(r.Body).Decode(&req); e != nil {
			t.Fatal(e)
		}
		data := tushare.ResponseData{Fields: strings.Split(req.Fields, ",")}
		row := []any{"801010.SI", "一级", "801011.SI", "二级", "801012.SI", "三级", "000001.SZ", "20250513", nil, "Y"}
		if req.Params["is_new"] == "N" {
			row[8] = "20260101"
			row[9] = "N"
		} else {
			valid := append([]any{}, row...)
			valid[6] = "000002.SZ"
			data.Items = append(data.Items, valid)
		}
		data.Items = append(data.Items, row)
		raw, _ := json.Marshal(tushare.Response{Data: data})
		return &http.Response{StatusCode: 200, Body: io.NopCloser(bytes.NewReader(raw))}, nil
	})}))
	if e != nil {
		t.Fatal(e)
	}
	rows, e := (source{client: client}).industryCatalogue(context.Background())
	if e != nil || len(rows) != 1 || rows[0]["ts_code"] != "000002.SZ" {
		t.Fatal("ambiguous security must be omitted", e)
	}
}
