package breadth

import (
	"context"
	domain "github.com/agoXQ/QuantLab/app/market/domain/breadth"
	"github.com/agoXQ/QuantLab/app/market/infrastructure/provider/tushare"
	"testing"
)

func TestMonthly(t *testing.T) {
	ctx := context.Background()
	db := seed(t)
	p, e := Audit(ctx, db, "2025-01-04", 1, 300)
	check(t, e)
	var g Gap
	for _, v := range p.Gaps {
		if v.Dataset == "verify_members" {
			t.Errorf("daily placeholder remains")
			break
		}
		if v.Dataset == "index_weight" && v.Code == "000852.SH" && v.Day == "2024-12-01" {
			g = v
		}
	}
	if g.Code == "" {
		t.Fatal("missing prior-month anchor request")
	}
	source := func(ctx context.Context, name string, params map[string]any, f string) (*tushare.Response, error) {
		if params["start_date"] != "20241201" || params["end_date"] != "20241231" || params["index_code"] != g.Code || params["ts_code"] != nil {
			t.Fatal(params)
		}
		return &tushare.Response{Data: tushare.ResponseData{Fields: []string{"trade_date", "index_code", "con_code", "weight"}, Items: [][]any{{"20241230", g.Code, "000001.SZ", 0.5}}}}, nil
	}
	n, e := Fetch(ctx, db, p, p.Digest, []Gap{g}, source)
	check(t, e)
	if n != 1 {
		t.Fatal(n)
	}
	d, _ := source(ctx, "", map[string]any{"start_date": "20241201", "end_date": "20241231", "index_code": g.Code}, "")
	for _, row := range [][]any{{"20250101", g.Code, "000001.SZ", 1}, {"20241205", "000300.SH", "000001.SZ", 1}, {"20241205", g.Code, "000001.SZ", 0}} {
		d.Data.Items = [][]any{row}
		if _, e := normalize(g, d.Data, map[string]bool{}, 0); e == nil {
			t.Fatal(row)
		}
	}
}

func TestIdentityAfterChange(t *testing.T) {
	stocks := []domain.Listing{
		{Code: "830001.BJ", ID: "B", Status: "L", From: "2020-01-01", Until: "2026-12-01"},
		{Code: "920001.BJ", ID: "B", Status: "L", From: "2026-12-01"},
		{Code: "688496.SH", ID: "D", Status: "D", From: "2022-12-28", Until: "2026-12-11"},
	}
	s := domain.Snapshot{Day: "2026-11-30", Codes: []string{"830001.BJ", "688496.SH"}}
	codes, e := mapMembers(s, stocks, map[string]string{"B": "920001.BJ"})
	check(t, e)
	if len(codes) != 1 || codes[0] != "920001.BJ" {
		t.Fatal(codes)
	}
	s.Codes = []string{"920001.BJ"}
	if _, e = mapMembers(s, stocks, map[string]string{"B": "920001.BJ"}); e == nil {
		t.Fatal("future code")
	}
}

func TestWarmupPlan(t *testing.T) {
	db := seed(t)
	ctx := context.Background()
	// One confirmed halt in the 249-session warmup needs one extra bar.
	_, e := db.Exec(`insert into market_ingest.batch(source,dataset,trade_date,status,row_count) values('daoshare','suspend_d','2024-04-10','complete',1);
 insert into market_ingest.stock_suspension values('daoshare','2024-04-10','000001.SZ','S','');
 update market_ingest.daily_price set close=null where dataset='daily' and ts_code='000001.SZ' and trade_date='2024-04-10'`)
	check(t, e)
	t.Cleanup(func() {
		_, e := db.Exec(`delete from market_ingest.batch where dataset='suspend_d' and trade_date='2024-04-10';
 delete from market_ingest.stock_suspension where ts_code='000001.SZ' and trade_date='2024-04-10';
 update market_ingest.daily_price set close=50 where dataset='daily' and ts_code='000001.SZ' and trade_date='2024-04-10'`)
		check(t, e)
	})
	p, e := Audit(ctx, db, "2025-01-04", 60, 600)
	check(t, e)
	if p.From != "2024-03-01" || p.DisplayFrom != "2024-11-06" {
		t.Fatal("missed confirmed halt", p.From, p.DisplayFrom)
	}
}
