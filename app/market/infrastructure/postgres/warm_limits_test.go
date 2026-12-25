package postgres

import (
	"context"
	"fmt"
	"os"
	"runtime"
	"testing"
	"time"

	"github.com/agoXQ/QuantLab/app/market/pb"
)

func TestWarmLimitMemory(t *testing.T) {
	codes := make([]string, 5585)
	for i := range codes {
		codes[i] = fmt.Sprintf("%06d", i)
	}
	runtime.GC()
	var a, b runtime.MemStats
	runtime.ReadMemStats(&a)
	start := time.Now()
	var book []*dailyLimits
	index := newWarmIndex(codes)
	days := 120
	if os.Getenv("WARM_SCALE") == "full" {
		days = 1133
	}
	legacy := os.Getenv("WARM_SCALE") == "baseline"
	for i := 0; i < days; i++ {
		if legacy {
			d := &dailyLimits{levels: make(map[string][2]string, len(codes))}
			for _, code := range codes {
				d.levels[code] = [2]string{priceKey("11.123456"), priceKey("9.00000001")}
			}
			book = append(book, d)
			continue
		}
		w, e := index.day()
		if e != nil {
			t.Fatal(e)
		}
		d := &dailyLimits{warm: w}
		for _, code := range codes {
			if e := w.put(code, "11.123456|9.00000001"); e != nil {
				t.Fatal(e)
			}
		}
		book = append(book, d)
	}
	runtime.GC()
	runtime.ReadMemStats(&b)
	for _, d := range book {
		for _, c := range codes {
			if d.pair(c) != [2]string{priceKey("11.123456"), priceKey("9.00000001")} {
				t.Fatal(c)
			}
		}
	}
	t.Log("live heap delta", int64(b.HeapAlloc)-int64(a.HeapAlloc), "elapsed", time.Since(start))
	if !legacy && int64(b.HeapAlloc)-int64(a.HeapAlloc) > int64(days*110000+2<<20) {
		t.Error("live day table exceeds budget")
	}
}

func TestCompactExact(t *testing.T) {
	for _, raw := range []string{"", "0", "1", "32.4400", "0.00000000000000000001", "999999999999.123456", "-3", "x"} {
		v, e := compactPrice(raw)
		if e != nil || expandPrice(v) != priceKey(raw) {
			t.Fatalf("price %s %v", raw, e)
		}
	}
	if _, e := compactPrice("999999999999.12345678"); e == nil {
		t.Fatal("must decline unsafe price")
	}
	w := newWarmIndex([]string{"A", "B"})
	w.remaining = 32
	day, e := w.day()
	if e != nil {
		t.Fatal(e)
	}
	if _, e = w.day(); e == nil {
		t.Fatal("exceeded budget")
	}
	for i := 0; i < 2; i++ {
		if e = day.put("A", "11.25|9"); e != nil {
			t.Fatal(e)
		}
	}
	if day.pair("A") != [2]string{} || day.pair("B") != [2]string{} {
		t.Fatal("invalid levels")
	}
}

func TestWarmSQLParity(t *testing.T) {
	db := coverageDB(t)
	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	_, err = tx.Exec(`alter table security add column exchange text;
 insert into security(id,stock_code,exchange) values(1,'600001','SSE'),(2,'600002','SSE');
 create schema market_ingest;
 create table market_ingest.daily_revision(id bigint,source text,dataset text,trade_date date,visible_at timestamptz,withdrawn bool,revision_scope text);
 create table market_ingest.daily_revision_row(revision_id bigint,object_code text,payload jsonb);
 insert into market_ingest.daily_revision values(1,'daoshare','stk_limit','2025-01-02',now(),false,'full');
 insert into market_ingest.daily_revision_row values(1,'600001.SH','{"ts_code":"600001.SH","trade_date":"20250102","up_limit":11.2200,"down_limit":9.0045}');`)
	if err != nil {
		t.Fatal(err)
	}
	q := &pb.CoverageRequest{Start: "2025-01-02", End: "2025-01-02", DataVersion: "tushare-daily-raw-v1", Codes: []string{"600001", "600002"}}
	c := context.WithValue(t.Context(), warmKey{}, true)
	old, err := readLimits(t.Context(), tx, q, false)
	if err != nil {
		t.Fatal(err)
	}
	got, err := readLimits(c, tx, q, true)
	if err != nil {
		t.Fatal(err)
	}
	if got[q.Start] == nil || got[q.Start].warm == nil || got[q.Start].levels != nil {
		t.Fatal("unbounded fallback")
	}
	for _, k := range q.Codes {
		if got[q.Start].pair(k) != old[q.Start].pair(k) {
			t.Fatal(k)
		}
	}
	if got[q.Start].pair("600001")[0] != priceKey("11.22") {
		t.Fatal("empty result")
	}
	if _, err = tx.Exec("update market_ingest.daily_revision set revision_scope='partial'"); err != nil {
		t.Fatal(err)
	}
	if _, err = readLimits(c, tx, q, true); err != errWarmBudget {
		t.Fatal("partial revision not deferred", err)
	}
}
