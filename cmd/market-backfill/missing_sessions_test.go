package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/agoXQ/QuantLab/app/market/infrastructure/postgres/market_ingest"
	"github.com/agoXQ/QuantLab/app/market/infrastructure/provider/tushare"
)

// TestMissingSessions stages only the precomputed public-session difference.
// Do not use the production database as a destination.
func TestMissingSessions(t *testing.T) {
	dsn := os.Getenv("QL44_DISPOSABLE")
	if dsn == "" {
		t.Skip("requires an isolated calendar and missing(day,dataset)")
	}
	if !strings.HasPrefix(dsn, "postgres://postgres@127.0.0.1:") {
		t.Fatal("local postgres only")
	}
	db, e := sql.Open("postgres", dsn)
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	ctx := t.Context()
	store, e := marketingest.OpenExisting(ctx, db, "daoshare")
	if e != nil {
		t.Fatal(e)
	}
	defer store.Close()
	client, e := tushare.NewClient(os.Getenv("DAOSHARE_API_KEY"), tushare.WithEndpoint(endpoint), tushare.WithHTTPClient(&http.Client{Timeout: 30 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}), tushare.WithRequestInterval(350*time.Millisecond), tushare.WithBeforeRequest(func(c context.Context) error { return store.Reserve(c, 7800) }))
	if e != nil {
		t.Fatal(e)
	}
	provider := source{client: client}
	rs, e := db.QueryContext(ctx, `select day,dataset from missing m where dataset in ('daily','daily_basic','stk_limit','suspend_d','adj_factor','sw_daily') and not exists(select from market_ingest.daily_revision r where r.dataset=m.dataset and r.trade_date=m.day and source='daoshare') order by day,dataset`)
	if e != nil {
		t.Fatal(e)
	}
	defer rs.Close()
	n := 0
	failures := 0
	for rs.Next() {
		var day time.Time
		var api string
		if e = rs.Scan(&day, &api); e != nil {
			t.Fatal(e)
		}
		values, err := provider.onDay(ctx, api, day)
		if err == nil {
			err = store.SaveSession(ctx, api, day, values)
		}
		if err != nil {
			t.Errorf("%s %s %v", api, day.Format(time.DateOnly), err)
			failures++
			if failures >= 5 {
				t.Fatal("stopping repeated failures")
			}
			continue
		}
		n++
		if n%40 == 0 {
			t.Log("staged", n)
		}
	}
	if e = rs.Err(); e != nil {
		t.Fatal(e)
	}
	t.Log("new sessions", n)
}

// Re-validate the staged batch without another vendor call.
func TestRecheckMissingSessions(t *testing.T) {
	dsn := os.Getenv("QL44_DISPOSABLE")
	if dsn == "" {
		t.Skip("requires isolated missing-session archive")
	}
	if !strings.HasPrefix(dsn, "postgres://postgres@127.0.0.1:") {
		t.Fatal("local only")
	}
	db, e := sql.Open("postgres", dsn)
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	ctx := t.Context()
	s, e := marketingest.OpenExisting(ctx, db, marketingest.DailySource)
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	rs, e := db.Query(`select r.trade_date,r.dataset,r.fingerprint,jsonb_agg(payload order by ordinal)
 from missing m join market_ingest.daily_revision r on r.trade_date=m.day and m.dataset=r.dataset
 join market_ingest.daily_revision_row on r.id=revision_id
 where r.dataset in ('daily','sw_daily') and not r.withdrawn and r.revision_scope='full' and r.visible_at=r.observed_at
 group by r.id having count(*)=r.row_count order by 1`)
	if e != nil {
		t.Fatal(e)
	}
	defer rs.Close()
	n := 0
	for rs.Next() {
		var day time.Time
		var ds, h string
		var raw []byte
		if e = rs.Scan(&day, &ds, &h, &raw); e != nil {
			t.Fatal(e)
		}
		var rows []map[string]any
		if !marketingest.MatchesRevision(raw, h) || json.Unmarshal(raw, &rows) != nil {
			t.Fatal("fingerprint mismatch", ds, day)
		}
		if e = s.SaveSession(ctx, ds, day, rows); e != nil {
			t.Fatal(ds, day, e)
		}
		n++
	}
	if rs.Err() != nil || n != 85 {
		t.Fatal(rs.Err(), n)
	}
	var admitted int
	if e = db.QueryRow(`select count(distinct (r.dataset,r.trade_date)) from missing m join market_ingest.daily_revision r on r.trade_date=m.day and m.dataset=r.dataset where r.dataset in ('daily','sw_daily') and visible_at=((trade_date+time '23:59:59.999999') at time zone 'Asia/Shanghai')`).Scan(&admitted); e != nil || admitted != 85 {
		t.Fatal(e, admitted)
	}
}
