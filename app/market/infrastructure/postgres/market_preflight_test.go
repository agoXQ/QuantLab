package postgres

import (
	"database/sql"
	"testing"

	"github.com/agoXQ/QuantLab/app/market/pb"
)

func threeVenuePreview(t *testing.T, n int, change string, strict bool) *CoverageDetails {
	t.Helper()
	db := coverageDB(t)
	tx, err := db.BeginTx(t.Context(), &sql.TxOptions{Isolation: sql.LevelRepeatableRead})
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	_, err = tx.Exec(`create schema market_ingest;
 create table market_ingest.daily_revision(id bigint,source text default 'daoshare',dataset text,trade_date date,visible_at timestamptz default now(),withdrawn bool default false,revision_scope text default 'full');
 create table market_ingest.daily_revision_row(revision_id bigint,object_code text,payload jsonb);
 alter table security add column exchange text, add column asset_type text default 'STOCK';
 insert into trading_calendar values('2025-11-06',true),('2025-11-07',true);
 insert into security(id,stock_code,exchange) values(1,'920003','BSE'),(2,'000001','SZSE'),(3,'600001','SSE');
 insert into market_bar select stock_code, trade_date,'day',11,11,9,10,100,1,1,'tushare-daily-raw-v1' from security cross join trading_calendar;
 insert into market_ingest.daily_revision(id,dataset,trade_date) values(1,'stk_limit','2025-11-07'),(2,'stock_basic','2026-12-31');
 insert into market_ingest.daily_revision_row select 1,c,jsonb_build_object('ts_code',c,'trade_date','20251107','up_limit',11,'down_limit',9) from unnest(array['920003.BJ','000001.SZ','600001.SH']) c;
 insert into market_ingest.daily_revision_row values(2,'920003.BJ','{"ts_code":"920003.BJ","list_date":"2025-11-07","exchange":"BSE"}');` + change)
	if err != nil {
		t.Fatal(err)
	}
	codes := []string{"000001", "600001", "920003"}
	if n > 3 {
		codes = append(coverageCodes(n-3), codes...)
		codes[0] = "400001"
	}
	q := &pb.CoverageRequest{Codes: codes, DataVersion: "tushare-daily-raw-v1", Start: "2025-11-07", End: "2025-11-07", Warmup: 1}
	c, err := PreviewInView(t.Context(), db, tx, q, strict)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestThreeVenueLimits(t *testing.T) {
	for _, n := range []int{999, 1000} {
		for _, change := range []string{"", "update market_ingest.daily_revision set revision_scope='partial' where id=1"} {
			if n < 1000 && change != "" {
				continue
			}
			o := threeVenuePreview(t, n, "delete from market_bar where stock_code='920003' and trade_date='2025-11-06';"+change, false).SessionsProof.Opening
			if o.Unknown != 0 || o.Checked != 3 || o.Hits["920003"]["2025-11-07"] != 1 {
				t.Errorf("pool=%d checked=%d unknown=%d hits=%v", n, o.Checked, o.Unknown, o.Hits)
			}
		}
	}
}

func TestVenueListing(t *testing.T) {
	c := threeVenuePreview(t, 3, "delete from market_bar where stock_code='920003' and trade_date='2025-11-06'", true)
	if !c.Ready || c.Unlisted != 1 || c.Missing != 0 {
		t.Fatalf("missing=%d unlisted=%d reason=%s", c.Missing, c.Unlisted, c.Reason)
	}
}

func TestVenueIdentityAndLimitsFailClosed(t *testing.T) {
	const absent = "delete from market_bar where stock_code='920003' and trade_date='2025-11-06';"
	for _, change := range []string{"update market_ingest.daily_revision set withdrawn=true where id=1", "insert into market_ingest.daily_revision_row select * from market_ingest.daily_revision_row where object_code='920003.BJ' and revision_id=1", "update market_ingest.daily_revision_row set payload=payload||'{\"trade_date\":\"20250202\"}'::jsonb where revision_id=1 and object_code='920003.BJ'", "update market_bar set open_price=12 where stock_code='920003'"} {
		for _, n := range []int{3, 1000} {
			c := threeVenuePreview(t, n, absent+change, false)
			want := 1
			if change == "update market_ingest.daily_revision set withdrawn=true where id=1" {
				want = 3
			}
			if c.SessionsProof.Opening.Unknown != want {
				t.Fatal("unconfirmed limit accepted", change, n)
			}
		}
	}
	for _, change := range []string{"update market_ingest.daily_revision set withdrawn=true where id=2", "update market_ingest.daily_revision_row set payload=payload||'{\"exchange\":\"SSE\"}'::jsonb where revision_id=2", "insert into market_ingest.daily_revision_row select * from market_ingest.daily_revision_row where revision_id=2", "delete from market_bar where stock_code='920003'"} {
		c := threeVenuePreview(t, 3, absent+change, true)
		if c.Ready || c.Reason == "" {
			t.Fatal("unverified listing or IPO day accepted", change)
		}
	}
}

func TestVenueListingWarmupExamples(t *testing.T) {
	db := coverageDB(t)
	tx, err := db.BeginTx(t.Context(), &sql.TxOptions{Isolation: sql.LevelRepeatableRead})
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	_, err = tx.Exec(`create schema market_ingest;
 create table market_ingest.daily_revision(id bigint,source text,dataset text,trade_date date,visible_at timestamptz,withdrawn bool);
 create table market_ingest.daily_revision_row(revision_id bigint,object_code text,payload jsonb);
 alter table security add column exchange text default 'BSE', add column asset_type text default 'STOCK';
 insert into security(id,stock_code) values(1,'920002'),(2,'920003'),(3,'920005');
 insert into trading_calendar values('2023-10-09',true);
 insert into market_ingest.daily_revision values(1,'daoshare','stock_basic','2026-12-31',now(),false);
 insert into market_ingest.daily_revision_row values(1,'920002.BJ','{"list_date":"2024-05-30"}'),(1,'920003.BJ','{"list_date":"2025-11-07"}'),(1,'920005.BJ','{"list_date":"2025-07-31"}')`)
	if err != nil {
		t.Fatal(err)
	}
	q := &pb.CoverageRequest{Codes: []string{"920002", "920003", "920005"}, Start: "2023-10-09", End: "2023-10-09", DataVersion: "tushare-daily-raw-v1"}
	c, err := PreviewInView(t.Context(), db, tx, q, true)
	if err != nil {
		t.Fatal(err)
	}
	if c.Unlisted != 3 || c.Missing != 0 || c.Reason != "NO_TRADABLE_SAMPLE" || c.SessionsProof.ListingRevision != 1 {
		t.Fatalf("bad pre-IPO coverage: %+v", c)
	}
}
