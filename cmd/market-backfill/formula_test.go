package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/agoXQ/QuantLab/app/market/infrastructure/provider/tushare"
)

func TestFormulaQueue(t *testing.T) {
	list, err := parseDatasets("formula_daily")
	if err != nil {
		t.Fatal(err)
	}
	for _, x := range []string{"tdx_index", "tdx_member", "tdx_daily", "sw_daily", "index_weight", "index_daily_major", "namechange", "bak_basic", "dividend", "formula_reports"} {
		if !slices.Contains(list, x) {
			t.Error(x)
		}
	}
}

func TestScheduledFormula(t *testing.T) {
	for _, lane := range []string{"daily", "history", "monthly"} {
		f := "../../deploy/quantlab-formula-" + lane
		service, e := os.ReadFile(f + ".service")
		if e != nil {
			t.Error(e)
			continue
		}
		for _, arg := range []string{"flock", "--daily-request-budget", "--datasets formula_daily", "--timeout"} {
			if !strings.Contains(string(service), arg) {
				t.Error(lane, arg)
			}
		}
		timer, e := os.ReadFile(f + ".timer")
		if e != nil || !strings.Contains(string(timer), "Asia/Shanghai") {
			t.Error(lane, e)
		}
	}
}

func TestFormulaDurability(t *testing.T) {
	db, s := coverageDB(t)
	ctx := t.Context()
	d, _ := time.Parse(time.DateOnly, "2025-04-09")
	_, e := db.Exec(`insert into market_ingest.daily_revision(source,dataset,trade_date,field_version,visible_at,observed_at,row_count,fingerprint,withdrawn) values('daoshare','stock_basic','2025-04-09',1,now(),now(),2,repeat('b',64),false);
 insert into market_ingest.daily_revision_row(revision_id,ordinal,object_code,payload) select max(id),1,'000011.SZ','{"list_date":"1999-01-01","delist_date":"2025-04-10"}' from market_ingest.daily_revision;
 insert into market_ingest.daily_revision_row(revision_id,ordinal,object_code,payload) select max(id),2,'000012.SZ','{"list_date":"2000-01-01"}' from market_ingest.daily_revision`)
	if e != nil {
		t.Fatal(e)
	}
	for _, lane := range []string{"daily", "history"} {
		codes, e := s.ReportQueue(ctx, d, d, lane, 1)
		if e != nil || len(codes) != 1 || codes[0] != "000011.SZ" {
			t.Fatal(codes, e)
		}
		if e = s.ReportAttempt(ctx, lane, codes[0], true); e != nil {
			t.Fatal(e)
		}
		codes, e = s.ReportQueue(ctx, d, d, lane, 1)
		if e != nil || len(codes) != 1 || codes[0] != "000012.SZ" {
			t.Fatal(codes, e)
		}
	}
	if e = s.Save(ctx, "tdx_index", d, []map[string]any{{"ts_code": "880001.TDX", "idx_count": 1}}); e != nil {
		t.Fatal(e)
	}
	member := map[string]any{"ts_code": "880001.TDX", "con_code": "000011.SZ"}
	if e = s.VerifyBoardCounts(ctx, d, []map[string]any{member}); e != nil {
		t.Fatal(e)
	}
	if e = s.VerifyBoardCounts(ctx, d, []map[string]any{member, {"ts_code": "399001.TDX", "con_code": "000011.SZ"}}); e != nil {
		t.Error("non-catalogue rows should be reported separately", e)
	}
	if s.VerifyBoardCounts(ctx, d, nil) == nil || s.VerifyBoardCounts(ctx, d, []map[string]any{member, member}) == nil {
		t.Fatal("partial or duplicate accepted")
	}
	sample := []map[string]any{{"ts_code": "399107.SZ", "close": 10, "amount": 2000}}
	for i := 0; i < 2; i++ {
		if e = s.Save(ctx, "index_daily_major", d, sample); e != nil {
			t.Fatal(e)
		}
	}
	var n int
	if e = db.QueryRow("select count(*) from market_ingest.daily_revision where dataset='index_daily_major' and trade_date=$1", d).Scan(&n); e != nil || n != 1 {
		t.Fatal(n, e)
	}
	gaps, e := s.MissingIndexCodes(ctx, "index_daily_major", d, d, supplementalIndexCodes)
	if e != nil || !gaps["2025-04-09"] {
		t.Fatal(gaps, e)
	}
}

func TestFormulaIsolation(t *testing.T) {
	_, s := coverageDB(t)
	calls := map[string]int{}
	client, err := tushare.NewClient("fixture", tushare.WithHTTPClient(&http.Client{Transport: fixtureTransport(func(r *http.Request) (*http.Response, error) {
		var q tushare.Request
		if e := json.NewDecoder(r.Body).Decode(&q); e != nil {
			t.Fatal(e)
		}
		calls[q.APIName]++
		b, _ := json.Marshal(map[string]any{"code": 0, "data": map[string]any{"items": [][]any{}, "fields": strings.Split(q.Fields, ",")}})
		if q.APIName == "trade_cal" {
			b = []byte(`{"code":40203,"msg":"permission denied"}`)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(string(b)))}, nil
	})}))
	if err != nil {
		t.Fatal(err)
	}
	d, _ := time.Parse(time.DateOnly, "2026-11-14")
	e := synchronize(t.Context(), source{client: client, formula: true}, s, []string{"tdx_index", "tdx_member", "namechange"}, d, d, d, false, 0)
	if e == nil || calls["namechange"] != 1 || calls["tdx_member"] != 0 || calls["tdx_index"] != 0 {
		t.Fatalf("expected independent announcement refresh, got %v %v", calls, e)
	}
	if !retryable(fmt.Errorf("tushare http 429: quota")) {
		t.Fatal("429 should back off")
	}
}
