package main

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/agoXQ/QuantLab/app/market/infrastructure/postgres/market_ingest"
	"github.com/agoXQ/QuantLab/app/market/infrastructure/provider/tushare"
)

func coverageDB(t *testing.T) (*sql.DB, *marketingest.Store) {
	t.Helper()
	dsn := os.Getenv("CHART_COVERAGE_TEST_DSN")
	if dsn == "" {
		t.Skip("dedicated chart coverage database required")
	}
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	s, err := marketingest.Open(context.Background(), db, "daoshare")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	return db, s
}

func chartSource(t *testing.T, codes []string) source {
	client, err := tushare.NewClient("fixture", tushare.WithHTTPClient(&http.Client{Transport: fixtureTransport(func(r *http.Request) (*http.Response, error) {
		var req tushare.Request
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Fatal(err)
		}
		data := tushare.ResponseData{Fields: strings.Split(req.Fields, ",")}
		for i := int(req.Params["offset"].(float64)); i < len(codes) && len(data.Items) < int(req.Params["limit"].(float64)); i++ {
			row := []any{codes[i], req.Params["trade_date"]}
			for _, k := range data.Fields[2:] {
				if k == "etf_name" || k == "exchange" {
					row = append(row, "SH")
				} else {
					row = append(row, 1)
				}
			}
			data.Items = append(data.Items, row)
		}
		b, _ := json.Marshal(tushare.Response{Data: data})
		return &http.Response{StatusCode: 200, Body: io.NopCloser(bytes.NewReader(b))}, nil
	})}))
	if err != nil {
		t.Fatal(err)
	}
	return source{client: client}
}

func TestChartPartial(t *testing.T) {
	db, s := coverageDB(t)
	ctx := context.Background()
	day := time.Date(2026, 12, 18, 0, 0, 0, 0, time.UTC)
	_, err := db.Exec(`insert into market_ingest.daily_price(source,dataset,ts_code,trade_date,close)
 select 'daoshare',ds,code,'2026-12-18',10 from unnest(array['daily','fund_daily']) ds cross join unnest(array['600000.SH','000001.SZ','920001.BJ']) code on conflict do nothing;
 insert into market_ingest.security_reference(source,dataset,ts_code,list_status,list_date)
 select 'daoshare','etf_basic',ts_code,'L','2020-01-01' from market_ingest.daily_price where dataset='fund_daily' on conflict do nothing`)
	if err != nil {
		t.Fatal(err)
	}
	for _, api := range []string{"margin_detail", "cyq_perf", "bak_daily", "etf_share_size"} {
		codes := []string{"600000.SH"}
		if api == "margin_detail" {
			for i := 1; i < 2019; i++ {
				codes = append(codes, fmt.Sprintf("%06d.SH", 600000+i))
			}
		}
		var before, after int
		count := func(n *int) {
			if err := db.QueryRow("select count(*) from market_ingest.daily_revision where dataset=$1 and trade_date=$2", api, day).Scan(n); err != nil {
				t.Fatal(err)
			}
		}
		count(&before)
		err := syncDays(ctx, chartSource(t, codes), s, api, []time.Time{day}, true)
		count(&after)
		var status, detail string
		if e := db.QueryRow("select status,coalesce(detail,'') from market_ingest.batch where dataset=$1 and trade_date=$2", api, day).Scan(&status, &detail); e != nil {
			t.Fatal(e)
		}
		if err == nil || status != "partial" || after != before || !strings.Contains(detail, "SZ") {
			t.Errorf("%s status=%s detail=%s revisions=%d err=%v", api, status, detail, after-before, err)
		}
	}
}

func TestRepairChartDay(t *testing.T) {
	db, s := coverageDB(t)
	ctx := context.Background()
	const api = "margin_detail"
	day := time.Date(2026, 12, 24, 0, 0, 0, 0, time.UTC)
	if err := s.SaveCalendar(ctx, day, day, []time.Time{day}); err != nil {
		t.Fatal(err)
	}
	_, err := db.Exec(`insert into market_ingest.daily_price(source,dataset,ts_code,trade_date,close)
 select 'daoshare','daily',code,'2026-12-24',10 from unnest(array['600000.SH','000001.SZ','920001.BJ']) code on conflict do nothing`)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Save(ctx, api, day, []map[string]any{{"ts_code": "600000.SH", "rzye": 1}}); err != nil {
		t.Fatal(err)
	}
	revision := func() int64 {
		var id int64
		if e := db.QueryRow("select max(id) from market_ingest.daily_revision where dataset=$1 and trade_date=$2", api, day).Scan(&id); e != nil {
			t.Fatal(e)
		}
		return id
	}
	old := revision()
	full := chartSource(t, []string{"600000.SH", "000001.SZ", "920001.BJ"})
	if e := repairChartDay(ctx, full, s, api, day, old-1); e == nil || revision() != old {
		t.Error("stale evidence accepted")
	}
	budget, _ := tushare.NewClient("fixture", tushare.WithBeforeRequest(func(context.Context) error { return marketingest.ErrBudget }))
	if e := repairChartDay(ctx, source{client: budget}, s, api, day, old); !errors.Is(e, marketingest.ErrBudget) || revision() != old {
		t.Error("budget failure lost", e)
	}
	if e := repairChartDay(ctx, full, s, api, day, old); e != nil || revision() == old {
		t.Error("complete checkpoint masked missing markets", e)
	}
	now := revision()
	if e := repairChartDay(ctx, source{client: budget}, s, api, day, now); e != nil || revision() != now {
		t.Error("repeated a complete repair", e)
	}
	if e := syncDays(ctx, chartSource(t, []string{"600001.SH", "000001.SZ", "920001.BJ"}), s, api, []time.Time{day}, true); e == nil || revision() != now {
		t.Error("dropped previously valid same-day code")
	}
}

func TestAuditSessions(t *testing.T) {
	db, s := coverageDB(t)
	ctx := context.Background()
	day := time.Date(2026, 12, 18, 0, 0, 0, 0, time.UTC)
	if err := s.SaveCalendar(ctx, day, day.AddDate(0, 0, 1), []time.Time{day}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`insert into market_ingest.daily_price(source,dataset,ts_code,trade_date,close)
 select 'daoshare','daily',code,'2026-12-18',10 from unnest(array['600000.SH','000001.SZ','920001.BJ']) code on conflict do nothing`); err != nil {
		t.Fatal(err)
	}
	if err := s.Save(ctx, "margin_detail", day, []map[string]any{{"ts_code": "600000.SH", "rzye": 1}}); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := auditChartDays(ctx, s, "margin_detail", day, day.AddDate(0, 0, 1), &out); err != nil {
		t.Fatal(err)
	}
	var a marketingest.ChartAudit
	if err := json.Unmarshal(out.Bytes(), &a); err != nil || !strings.Contains(a.Gap, "BJ,SZ") || a.Revision == 0 {
		t.Fatal(out.String(), err)
	}
	if e := repairChartDay(ctx, chartSource(t, []string{"600000.SH", "000001.SZ", "920001.BJ"}), s, a.Dataset, day, a.Revision); e != nil {
		t.Fatal(e)
	}
	if err := repairChartDay(ctx, chartSource(t, nil), s, a.Dataset, day.AddDate(0, 0, 1), 0); err == nil || !strings.Contains(err.Error(), "closed") {
		t.Errorf("expected closed session refusal, got %v", err)
	}
}

func TestPublishedChartValues(t *testing.T) {
	db, s := coverageDB(t)
	ctx := context.Background()
	day := time.Date(2026, 12, 24, 0, 0, 0, 0, time.UTC)
	if e := s.SaveCalendar(ctx, day, day, []time.Time{day}); e != nil {
		t.Fatal(e)
	}
	if _, e := db.Exec(`insert into market_ingest.daily_price(source,dataset,ts_code,trade_date,close)
 select 'daoshare','daily',code,'2026-12-24',10 from unnest(array['600000.SH','000001.SZ','920001.BJ']) code on conflict do nothing`); e != nil {
		t.Fatal(e)
	}
	codes := []string{"600000.SH", "000001.SZ", "920001.BJ"}
	rows := []map[string]any{}
	for _, code := range codes {
		rows = append(rows, map[string]any{"ts_code": code, "selling": 0, "buying": nil})
	}
	if e := s.Save(ctx, "bak_daily", day, rows); e != nil {
		t.Fatal(e)
	}
	a, e := s.AuditChartDay(ctx, "bak_daily", day)
	if e != nil || a.Gap == "" {
		t.Fatal("null buying value counted as valid", e)
	}
	if e = repairChartDay(ctx, chartSource(t, codes), s, a.Dataset, day, a.Revision); e != nil {
		t.Fatal(e)
	}
	raw, e := (marketingest.Dashboard{DB: db}).ChartContext(ctx, "600000", a.Date, a.Date, "", "", "flow")
	if e != nil || !strings.Contains(string(raw), `"buy": 100`) {
		t.Fatal(string(raw), e)
	}
}
func TestChartETFUniverse(t *testing.T) {
	db, s := coverageDB(t)
	ctx := context.Background()
	day := time.Date(2026, 12, 23, 0, 0, 0, 0, time.UTC)
	_, err := db.Exec(`insert into market_ingest.daily_price(source,dataset,ts_code,trade_date,close)
 select 'daoshare','fund_daily',code,'2026-12-23',1 from unnest(array['510300.SH','159919.SZ','160105.SZ','160119.SZ','501001.SH','508001.SH','530001.SH','158008.OF']) code on conflict do nothing;
 insert into market_ingest.security_reference(source,dataset,ts_code,name,list_status,list_date)
 select 'daoshare','etf_basic',code,label,'L',date '2020-01-01'
 from (values ('510300.SH','沪深300ETF'),('159919.SZ','交易型基金'),('160105.SZ','配置混合(LOF)'),('160119.SZ','中证500ETF联接(LOF)-A'),('501001.SH','定开混合'),('508001.SH','产业园REIT'),('530001.SH','新ETF'),('158008.OF','场外别名ETF')) v(code,label) on conflict do nothing`)
	if err != nil {
		t.Fatal(err)
	}
	rows := []map[string]any{{"ts_code": "510300.SH", "total_share": 1}, {"ts_code": "159919.SZ", "total_share": 0}, {"ts_code": "530001.SH", "total_share": 2}}
	gap, e := s.CheckChartBatch(ctx, "etf_share_size", day, rows)
	if e != nil || gap != "" {
		t.Fatalf("non-ETF blocked valid shares: %s %v", gap, e)
	}
	if gap, e = s.CheckChartBatch(ctx, "etf_share_size", day, rows[:2]); e != nil || !strings.Contains(gap, "530001.SH") {
		t.Fatal(gap, e)
	}
}
func TestChartMarginOpening(t *testing.T) {
	db, s := coverageDB(t)
	ctx := context.Background()
	_, e := db.Exec(`insert into market_ingest.daily_price(source,dataset,ts_code,trade_date,close)
 select 'daoshare','daily',code,d,1 from unnest(array['600000.SH','000001.SZ','920001.BJ']) code cross join unnest(array[date '2023-02-10',date '2023-02-13']) d on conflict do nothing`)
	if e != nil {
		t.Fatal(e)
	}
	for _, n := range []int{10, 13} {
		d := time.Date(2023, 2, n, 0, 0, 0, 0, time.UTC)
		gap, e := s.CheckChartBatch(ctx, "margin_detail", d, []map[string]any{{"ts_code": "600000.SH"}, {"ts_code": "000001.SZ"}})
		if e != nil || n == 10 && gap != "" || n == 13 && gap != "missing 1: BJ" {
			t.Fatal(d, gap, e)
		}
	}
}

func TestPhaseTwoRepair(t *testing.T) {
	db, s := coverageDB(t)
	ctx := t.Context()
	day, _ := time.Parse(time.DateOnly, "2019-03-06")
	if e := s.SaveCalendar(ctx, day, day, []time.Time{day}); e != nil {
		t.Fatal(e)
	}
	if _, e := db.Exec(`insert into market_ingest.daily_price(source,dataset,ts_code,trade_date,close)
 select 'daoshare','daily',code,'2019-03-06',10 from unnest(array['600000.SH','000001.SZ']) code on conflict do nothing`); e != nil {
		t.Fatal(e)
	}
	if other, e := marketingest.OpenExisting(ctx, db, "daoshare"); e == nil {
		other.Close()
		t.Fatal("concurrent writer")
	}
	for _, api := range []string{"daily_basic", "stk_limit", "adj_factor"} {
		t.Run(api, func(t *testing.T) {
			partial := chartSource(t, []string{"600000.SH"})
			full := chartSource(t, []string{"600000.SH", "000001.SZ"})
			rows, e := partial.onDay(ctx, api, day)
			if e != nil {
				t.Fatal(e)
			}
			if e = s.Save(ctx, api, day, rows); e != nil {
				t.Fatal(e)
			}
			audit, e := s.AuditChartDay(ctx, api, day)
			if e != nil || !strings.Contains(audit.Gap, "000001.SZ") {
				t.Fatalf("claimed complete: %+v %v", audit, e)
			}
			if e = repairChartDay(ctx, partial, s, api, day, audit.Revision); e == nil {
				t.Fatal("partial revision accepted")
			}
			if e = repairChartDay(ctx, full, s, api, day, audit.Revision); e != nil {
				t.Fatal(e)
			}
			if e = repairChartDay(ctx, full, s, api, day, audit.Revision); e == nil {
				t.Fatal("stale writer accepted")
			}
			if api == "daily_basic" {
				rows, e := full.onDay(ctx, api, day)
				if e != nil {
					t.Fatal(e)
				}
				rows[0]["float_share"] = nil
				if gap, e := s.CheckChartBatch(ctx, api, day, rows); e != nil || gap == "" {
					t.Fatal(gap, e)
				}
			}
		})
	}
}
