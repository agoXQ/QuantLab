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

func TestBlockSourceResolvesDatedCatalogueAndWeights(t *testing.T) {
	var memberOffsets []int
	var industryStatuses []string
	var indexCalls []string
	client, err := tushare.NewClient("fixture", tushare.WithHTTPClient(&http.Client{Transport: fixtureTransport(func(r *http.Request) (*http.Response, error) {
		var req tushare.Request
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			return nil, err
		}
		data := tushare.ResponseData{Fields: strings.Split(req.Fields, ",")}
		switch req.APIName {
		case "tdx_member":
			if req.Params["trade_date"] != "20250513" {
				t.Fatalf("missing TDX trading date: %+v", req.Params)
			}
			offset := int(req.Params["offset"].(float64))
			memberOffsets = append(memberOffsets, offset)
			if offset == 0 {
				data.Items = [][]any{{"880001.TDX", "20250513", "000001.SZ", "深市同号"}}
				data.HasMore = true
			} else {
				data.Items = [][]any{{"880001.TDX", "20250513", "000001.SH", "沪市同号"}}
			}
		case "index_member_all":
			status := req.Params["is_new"].(string)
			industryStatuses = append(industryStatuses, status)
			if status == "Y" {
				data.Items = [][]any{{"801010.SI", "一级", "801011.SI", "二级", "801012.SI", "新三级", "000001.SZ", "20250513", nil, "Y"}}
			} else {
				data.Items = [][]any{{"801010.SI", "一级", "801011.SI", "二级", "801013.SI", "旧三级", "000001.SZ", "20240102", "20250513", "N"}}
			}
		case "index_weight":
			code := req.Params["index_code"].(string)
			indexCalls = append(indexCalls, code)
			if req.Params["start_date"] != "20250501" || req.Params["end_date"] != "20250531" {
				t.Fatalf("index weights missing month bounds: %+v", req.Params)
			}
			if code == "000688.SH" {
				data.Items = [][]any{{code, "688001.SH", "20250529", 2.0}}
			}
		default:
			t.Fatalf("unexpected request %s", req.APIName)
		}
		b, err := json.Marshal(tushare.Response{Data: data})
		if err != nil {
			return nil, err
		}
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(bytes.NewReader(b))}, nil
	})}))
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	p := source{client: client}
	day, _ := time.Parse(time.DateOnly, "2025-05-13")
	members, err := p.onDay(ctx, "tdx_member", day)
	if err != nil || len(members) != 2 || !reflect.DeepEqual(memberOffsets, []int{0, 1}) {
		t.Fatalf("expected both qualified members: %+v %v offset=%v", members, err, memberOffsets)
	}
	industry, err := p.industryCatalogue(ctx)
	if err != nil || len(industry) != 2 || industry[1]["out_date"] != "2025-05-13" || !reflect.DeepEqual(industryStatuses, []string{"Y", "N"}) {
		t.Fatalf("effective-dated industry catalogue: %+v %v", industry, err)
	}
	monthStart, _ := time.Parse(time.DateOnly, "2025-05-01")
	monthEnd, _ := time.Parse(time.DateOnly, "2025-05-31")
	weights, err := p.weightsIn(ctx, monthStart, monthEnd)
	if err != nil || len(indexCalls) != 5 || len(weights) != 1 || len(weights["2025-05-29"]) != 1 ||
		weights["2025-05-29"][0]["ts_code"] != "000688.SH" {
		t.Fatalf("weight snapshot should retain vendor date: %+v %v calls=%v", weights, err, indexCalls)
	}
}
