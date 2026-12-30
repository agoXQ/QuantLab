package main

import (
	"bytes"
	"database/sql"
	"encoding/json"
	m "github.com/agoXQ/QuantLab/app/market/infrastructure/postgres/market_ingest"
	"github.com/agoXQ/QuantLab/app/market/infrastructure/provider/tushare"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Only load complete issuer-day feeds into a disposable local database.
func TestIsolatedPublicFeed(t *testing.T) {
	root := os.Getenv("QL_V15_PUBLIC")
	if root == "" {
		t.Skip("requires temporary public feed extract")
	}
	dsn := os.Getenv("MARKET_INGEST_TEST_DSN")
	u, e := url.Parse(dsn)
	if e != nil || u.Hostname() != "127.0.0.1" || u.Path != "/v15" {
		t.Fatal("isolated v15 database required")
	}
	db, e := sql.Open("postgres", dsn)
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	ctx := t.Context()
	store, e := m.Open(ctx, db, m.DailySource)
	if e != nil {
		t.Fatal(e)
	}
	defer store.Close()
	read := func(name string) []map[string]any {
		raw, e := os.ReadFile(filepath.Join(root, name))
		if e != nil {
			t.Fatal(e)
		}
		var a []map[string]any
		if e = json.Unmarshal(raw, &a); e != nil {
			t.Fatal(e)
		}
		return a
	}
	day, _ := time.Parse(marketDate, "20250627")
	members := read("dc_member-20250627")
	if len(members) != 66756 {
		t.Fatal("incomplete day")
	}
	for i := 0; i < 2; i++ {
		if e = store.Save(ctx, "dc_member", day, members); e != nil {
			t.Fatal(e)
		}
	}
	var revisions, unique int
	e = db.QueryRow("select count(distinct id),count(distinct (object_code,payload->>'con_code')) from market_ingest.daily_revision join market_ingest.daily_revision_row on id=revision_id where source='daoshare' and dataset='dc_member' and trade_date=$1", day).Scan(&revisions, &unique)
	if e != nil || revisions != 1 || unique != len(members) {
		t.Fatal(e, revisions, unique)
	}
	t.Log("member revisions, unique", revisions, unique)
	client, e := tushare.NewClient("offline", tushare.WithHTTPClient(&http.Client{Transport: fixtureTransport(func(r *http.Request) (*http.Response, error) {
		var req tushare.Request
		if e := json.NewDecoder(r.Body).Decode(&req); e != nil || req.APIName != "dividend" {
			t.Fatal(e)
		}
		data := tushare.ResponseData{Fields: strings.Split(req.Fields, ",")}
		for _, v := range read("dividend-" + req.Params["ex_date"].(string)) {
			var row []any
			for _, f := range data.Fields {
				row = append(row, v[f])
			}
			data.Items = append(data.Items, row)
		}
		raw, e := json.Marshal(tushare.Response{Data: data})
		return &http.Response{StatusCode: 200, Body: io.NopCloser(bytes.NewReader(raw))}, e
	})}))
	if e != nil {
		t.Fatal(e)
	}
	provider := source{client: client}
	files, _ := filepath.Glob(filepath.Join(root, "dividend-*"))
	if len(files) != 21 {
		t.Fatal("expected 21 sessions")
	}
	events, unknown := 0, 0
	for _, f := range files {
		d, e := time.Parse(marketDate, strings.TrimPrefix(filepath.Base(f), "dividend-"))
		if e != nil {
			t.Fatal(e)
		}
		rows, e := provider.onDay(ctx, "dividend_v2", d)
		if e != nil {
			t.Error(e)
			continue
		}
		for _, row := range rows {
			events++
			if row["unresolved"] == true {
				unknown++
			}
		}
		if e = store.SaveSession(ctx, "dividend_v2", d, rows); e != nil {
			t.Error(e)
		}
	}
	t.Log("candidate issuers, unresolved", events, unknown)
}
