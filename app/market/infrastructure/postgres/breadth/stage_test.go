package breadth

import (
	"context"
	"errors"
	"github.com/agoXQ/QuantLab/app/market/infrastructure/provider/tushare"
	"slices"
	"strings"
	"testing"
)

func TestStage(t *testing.T) {
	ctx := context.Background()
	db := seed(t)
	p, e := Audit(ctx, db, "2025-01-04", 1, 1200)
	check(t, e)
	// Use an unfilled index so repeated tests exercise the same checkpoint.
	g := Gap{Day: p.To, Dataset: "index_daily", Code: "000852.SH", Pages: 1}
	call := 0
	source := func(ctx context.Context, name string, params map[string]any, fields string) (*tushare.Response, error) {
		call++
		return &tushare.Response{Data: tushare.ResponseData{Fields: []string{"ts_code", "trade_date", "close"}, Items: [][]any{{"000852.SH", "20250104", 123.5}}}}, nil
	}
	n, e := Fetch(ctx, db, p, p.Digest, []Gap{g}, source)
	check(t, e)
	if n != 1 {
		t.Fatal("missing staged page", n)
	}
	_, e = Fetch(ctx, db, p, p.Digest, []Gap{g}, source)
	check(t, e)
	if call > 1 {
		t.Fatal("repeat network call")
	}
	if _, e = Fetch(ctx, db, p, "invalid", []Gap{g}, source); !errors.Is(e, ErrConflict) {
		t.Fatal("wrong digest accepted")
	}
	g.Code = "000300.SH"
	if _, e = Fetch(ctx, db, p, p.Digest, []Gap{g}, source); e == nil {
		t.Fatal("unplanned object")
	}
	var count int
	check(t, db.QueryRow("select count(*) from market_ingest.daily_price where trade_date='2025-01-04' and dataset='index_daily'").Scan(&count))
	if count != 1 {
		t.Fatal("shared quote changed")
	}
}
func TestPageEvidence(t *testing.T) {
	g := Gap{Day: "2025-01-04", Dataset: "daily"}
	for _, rows := range [][][]any{nil, {{"000001.SZ", "20250103", 1.0}}, {{"000001.SZ", "20250104", 0.0}}, {{"000001.SZ", "20250104", 1.0}, {"000001.SZ", "20250104", 1.0}}} {
		if _, e := normalize(g, tushare.ResponseData{Fields: []string{"ts_code", "trade_date", "close"}, Items: rows}, map[string]bool{}, 0); e == nil {
			t.Errorf("invalid page accepted: %v", rows)
		}
	}
}

func TestResume(t *testing.T) {
	db := seed(t)
	ctx := context.Background()
	p, e := Audit(ctx, db, "2025-01-04", 1, 3)
	check(t, e)
	g := Gap{Day: p.From, Dataset: "suspend_d", Pages: 1}
	_, e = db.Exec(stageSchema)
	check(t, e)
	// Reset just this disposable fixture to simulate a fresh import.
	_, e = db.Exec("delete from breadth.source_page where plan=$1", p.Digest)
	check(t, e)
	_, e = db.Exec("delete from breadth.request_count where plan=$1", p.Digest)
	check(t, e)
	var offsets []int
	mock := func(_ context.Context, _ string, params map[string]any, _ string) (*tushare.Response, error) {
		off := params["offset"].(int)
		offsets = append(offsets, off)
		if len(offsets) == 2 {
			return nil, errors.New("offline")
		}
		code := "000001.SZ"
		if off != 0 {
			code = "000002.SZ"
		}
		return &tushare.Response{Data: tushare.ResponseData{Fields: []string{"ts_code", "trade_date", "suspend_type", "suspend_timing"}, Items: [][]any{{code, strings.ReplaceAll(g.Day, "-", ""), "S", ""}}, HasMore: off == 0}}, nil
	}
	n, e := Fetch(ctx, db, p, p.Digest, []Gap{g}, mock)
	if n != 1 || e == nil {
		t.Fatal("partial marked complete")
	}
	n, e = Fetch(ctx, db, p, p.Digest, []Gap{g}, mock)
	check(t, e)
	if n != 2 || !slices.Equal(offsets, []int{0, 1, 1}) {
		t.Fatal(n, offsets)
	}
	g.Day = p.To
	if _, e = Fetch(ctx, db, p, p.Digest, []Gap{g}, mock); e == nil || len(offsets) != 3 {
		t.Fatal("exceeded budget")
	}
}

func TestTruncation(t *testing.T) {
	db := seed(t)
	ctx := context.Background()
	p, e := Audit(ctx, db, "2025-01-04", 1, 321)
	check(t, e)
	g := Gap{Day: p.From, Dataset: "suspend_d", Pages: 1}
	mock := func(_ context.Context, _ string, params map[string]any, _ string) (*tushare.Response, error) {
		d := tushare.ResponseData{Fields: []string{"ts_code", "trade_date", "suspend_type", "suspend_timing"}, Items: [][]any{}}
		if params["offset"] == 0 {
			d.Items = [][]any{{"000001.SZ", strings.ReplaceAll(g.Day, "-", ""), "S", ""}}
			d.HasMore = true
		}
		return &tushare.Response{Data: d}, nil
	}
	if _, e = Fetch(ctx, db, p, p.Digest, []Gap{g}, mock); e == nil {
		t.Error("promised next page missing")
	}
}
func TestPageTypes(t *testing.T) {
	for _, tc := range []struct {
		dataset string
		row     []any
		valid   bool
	}{
		{"bak_basic", []any{"000001.SZ", "20250104", "ST sample", "20230301"}, true},
		{"bak_basic", []any{"000001.SZ", "20250104", "ST sample", "20250105"}, false},
		{"adj_factor", []any{"000001.SZ", "20250104", 1.3}, true},
		{"suspend_d", []any{"000001.SZ", "20250104", "R", "10:00"}, true},
		{"daily", []any{"000001.SZ", "20250104", 5.2}, true},
	} {
		d := tushare.ResponseData{Fields: strings.Split(fields[tc.dataset], ","), Items: [][]any{tc.row}}
		seen := map[string]bool{}
		g := Gap{Day: "2025-01-04", Dataset: tc.dataset}
		if _, e := normalize(g, d, seen, 0); (e == nil) != tc.valid {
			t.Errorf("unexpected validation %v", tc)
		}
		if _, e := normalize(g, d, seen, 1); e == nil {
			t.Errorf("duplicate on next page %v", tc)
		}
	}
}
