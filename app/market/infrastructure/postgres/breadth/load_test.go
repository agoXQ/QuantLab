package breadth

import (
	"context"
	"database/sql"
	"fmt"
	marketingest "github.com/agoXQ/QuantLab/app/market/infrastructure/postgres/market_ingest"
	"os"
	"sort"
	"sync"
	"testing"
	"time"
)

func TestBreadthLoad(t *testing.T) {
	duration := os.Getenv("BREADTH_LOAD")
	if duration == "" {
		t.Skip("opt-in isolated performance run")
	}
	span, e := time.ParseDuration(duration)
	check(t, e)
	db := fixture(t)
	ctx := context.Background()
	_, e = db.Exec(schema)
	check(t, e)
	version := fmt.Sprint("load-", time.Now().UnixNano())
	t.Cleanup(func() {
		for _, table := range []string{"feature", "calendar", "total"} {
			_, e := db.Exec("delete from breadth."+table+" where version=$1", version)
			check(t, e)
		}
	})
	_, e = db.Exec("insert into breadth.calendar select $1,date '2025-01-04'-i,true from generate_series(0,308)i", version)
	check(t, e)
	_, e = db.Exec(`insert into breadth.feature select $1,date '2025-01-04'-i,lpad(j::text,6,'0')||'.SZ','sample',12,array[3,3,3,3],array_fill('10'::text,array[12]) from generate_series(0,308)i,generate_series(1,5500)j`, version)
	check(t, e)
	_, e = db.Exec(rollup, version)
	check(t, e)
	_, e = db.Exec("analyze breadth.feature")
	check(t, e)
	args := []any{version, "2025-01-04", "all", "", nil}
	run := func(detail bool) error {
		tx, e := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
		if e != nil {
			return e
		}
		defer tx.Rollback()
		if detail {
			var x Result
			x, e = page(ctx, tx, Query{Page: 1, Metric: "above", Period: 20}, "load", args)
			if e == nil && x["total"] != 5500 {
				return fmt.Errorf("wrong count %v", x["total"])
			}
		} else {
			var x Result
			x, e = overview(ctx, tx, args, Result{"date": "2025-01-04"})
			if e == nil && x["summary"].([]Result)[1]["eligible"] != 5500 {
				return fmt.Errorf("wrong summary")
			}
		}
		return e
	}
	start := time.Now()
	check(t, run(false))
	cold := time.Since(start)
	var times [2][]time.Duration
	var lock sync.Mutex
	var wg sync.WaitGroup
	end := time.Now().Add(span)
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			for time.Now().Before(end) {
				s := time.Now()
				e := run(i%2 == 1)
				if e != nil {
					t.Error(e)
					return
				}
				lock.Lock()
				times[i%2] = append(times[i%2], time.Since(s))
				lock.Unlock()
				i++
				time.Sleep(50 * time.Millisecond)
			}
		}(i)
	}
	wg.Wait()
	t.Log("cold", cold)
	if cold > 3*time.Second {
		t.Error("cold budget")
	}
	for i, x := range times {
		if len(x) == 0 {
			t.Fatal("no data")
		}
		sort.Slice(x, func(i, j int) bool { return x[i] < x[j] })
		p := x[len(x)*95/100]
		t.Log(i, len(x), p)
		if p > time.Second/time.Duration(i+1) {
			t.Error("p95 above budget")
		}
	}
}

// Exercise the old endpoint first, just as MarketOverview does. Each paired
// sample runs the same operation before optionally opening the breadth panel.
func TestOverviewBaseline(t *testing.T) {
	if os.Getenv("BREADTH_BASELINE") == "" {
		t.Skip("opt-in timing comparison")
	}
	db := seed(t)
	ctx := context.Background()
	_, e := Build(ctx, db, "2025-01-04")
	check(t, e)
	_, e = db.Exec("insert into market_ingest.market_overview values('daoshare','2025-01-04',25,25,0,0,0,10000) on conflict do nothing")
	check(t, e)
	repo := marketingest.Dashboard{DB: db}
	var samples [2][]time.Duration
	for i := 0; i < 1020; i++ {
		j := (i/2 + i) % 2
		start := time.Now()
		_, e := repo.Overview(ctx, "2025-01-04")
		check(t, e)
		if i >= 20 {
			samples[j] = append(samples[j], time.Since(start))
		}
		if j == 1 {
			_, e := Read(ctx, db, Query{Date: "2025-01-04", Scope: "all"})
			check(t, e)
		}
	}
	var p95 [2]time.Duration
	for j, values := range samples {
		sort.Slice(values, func(a, b int) bool { return values[a] < values[b] })
		p95[j] = values[len(values)*95/100]
	}
	t.Log("overview P95 baseline, panel enabled", p95)
	if p95[1] > p95[0]*11/10 {
		t.Error("original endpoint regression")
	}
}
