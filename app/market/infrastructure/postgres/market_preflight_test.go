package postgres

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"github.com/agoXQ/QuantLab/app/market/pb"
	"github.com/agoXQ/QuantLab/pkg/replaydata"
)

func threeVenuePreview(t *testing.T, n int, change string, strict bool) *CoverageDetails {
	t.Helper()
	return venuePreview(t, t.Context(), n, change, strict, nil, 1)
}
func venuePreview(t *testing.T, ctx context.Context, n int, change string, strict bool, sink CoverageRows, warmup int32) *CoverageDetails {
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
	q := &pb.CoverageRequest{Codes: codes, DataVersion: "tushare-daily-raw-v1", Start: "2025-11-07", End: "2025-11-07", Warmup: warmup}
	c, err := PreviewWithRows(ctx, db, tx, q, strict, sink)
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

type ipoRows struct{ observedRows }

func (*ipoRows) OpeningPrices(_ context.Context, visit func([]string, []int64, []string) error) error {
	day := time.Date(2025, 11, 7, 0, 0, 0, 0, time.UTC).Unix()/86400 - 10957
	return visit([]string{"000001", "600001", "920003"}, []int64{day, day, day}, []string{"11", "11", "11"})
}
func TestBSEFirstDay(t *testing.T) {
	const ipo = `delete from market_bar where stock_code='920003' and trade_date='2025-11-06';
 update market_ingest.daily_revision_row set payload=payload||'{"down_limit":0.000,"up_limit":99999.990}'::jsonb where revision_id=1 and object_code='920003.BJ';`
	for _, tc := range []struct {
		name   string
		n      int
		extra  string
		ctx    context.Context
		sink   CoverageRows
		warmup int32
	}{
		{"direct", 999, "", t.Context(), nil, 1},
		{"strict staged", 3, "", t.Context(), &ipoRows{}, 1},
		{"wide", 1000, "", t.Context(), nil, 1},
		{"partial", 1000, "update market_ingest.daily_revision set revision_scope='partial' where id=1", t.Context(), nil, 1},
		{"warm", 1000, "", context.WithValue(t.Context(), warmKey{}, true), nil, 1},
		{"first session", 3, "update security set listing_date='2025-11-07' where stock_code='920003'", t.Context(), nil, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := venuePreview(t, tc.ctx, tc.n, ipo+tc.extra, tc.sink != nil, tc.sink, tc.warmup)
			s := c.SessionsProof
			o := s.Opening
			if s.VenueVersion != chainVersion || o.Unknown != 0 || o.Checked != 3 || o.Hits["920003"]["2025-11-07"] != 0 || o.Up != 2 || o.Down != 0 || s.ListingRevision != 2 || o.Revisions["2025-11-07"] != 1 {
				t.Errorf("expected verified first day without hit, got %+v listing revision %d", o, s.ListingRevision)
			}
		})
	}
	for _, n := range []int{3, 1000} {
		for _, extra := range []string{
			`update market_ingest.daily_revision_row set payload=payload||'{"list_date":"2025-11-06"}' where revision_id=2`,
			"delete from market_ingest.daily_revision_row where revision_id=2",
			"update market_ingest.daily_revision set withdrawn=true where id=2",
			`update market_ingest.daily_revision_row set payload=payload||'{"up_limit":11}' where revision_id=1 and object_code='920003.BJ'`,
			`update market_ingest.daily_revision_row set payload=payload||'{"ts_code":"920004.BJ"}' where revision_id=1 and object_code='920003.BJ'`,
			"update market_bar set open_price=0 where stock_code='920003'",
			"insert into market_ingest.daily_revision_row select * from market_ingest.daily_revision_row where revision_id=1 and object_code='920003.BJ'",
			`update market_ingest.daily_revision_row set payload=payload||'{"down_limit":0,"up_limit":99999.99}' where object_code='600001.SH'`,
		} {
			c := threeVenuePreview(t, n, ipo+extra, false)
			if c.SessionsProof.Opening.Unknown != 1 {
				t.Errorf("pool=%d expected exactly one unverified: %s, got %+v", n, extra, c.SessionsProof.Opening)
			}
		}
		fresh := threeVenuePreview(t, n, ipo, false)
		frozen := WithFrozenVenues(t.Context(), fresh.SessionsProof)
		if rebuilt := venuePreview(t, frozen, n, ipo, false, nil, 1); rebuilt.Fingerprint != fresh.Fingerprint || rebuilt.SessionsProof.Opening.Unknown != 0 {
			t.Error("new first-day evidence not reproducible")
		}
		revised := venuePreview(t, frozen, n, ipo+"update market_ingest.daily_revision set id=3 where id=2;update market_ingest.daily_revision_row set revision_id=3 where revision_id=2", false, nil, 1)
		if revised.Fingerprint == fresh.Fingerprint {
			t.Error("listing revision not bound")
		}
		legacy := venuePreview(t, WithFrozenVenues(t.Context(), &replaydata.Sessions{VenueVersion: 1}), n, ipo, false, nil, 1)
		if legacy.SessionsProof.Opening.Unknown != 1 || legacy.SessionsProof.VenueVersion != 1 {
			t.Error("old frozen proof changed")
		}
	}
}

func TestSessionEnd(t *testing.T) {
	const retired = `delete from market_bar where stock_code='600001' and trade_date='2025-11-07';
 insert into market_ingest.daily_revision_row values(2,'600001.SH','{"ts_code":"600001.SH","list_date":"2001-01-01","exchange":"SSE","list_status":"D","delist_date":"2025-11-07"}');`
	c := threeVenuePreview(t, 3, retired, true)
	if !c.Ready || c.Missing != 0 || c.Unlisted != 2 || c.SessionsProof.Delisting["600001"] != "2025-11-07" || c.SessionsProof.ListingRevision != 2 {
		t.Errorf("expected a bound delisting day: missing=%d unlisted=%d reason=%s", c.Missing, c.Unlisted, c.Reason)
	}
	for _, change := range []string{
		"insert into market_ingest.daily_revision_row select revision_id,object_code,payload||'{\"list_status\":\"L\"}' from market_ingest.daily_revision_row where object_code='600001.SH'",
		"insert into market_bar values('600001','2025-11-07','day',10,10,10,10,100,1000,1,'tushare-daily-raw-v1')",
		"update market_ingest.daily_revision set withdrawn=true where id=2",
		"update market_ingest.daily_revision set revision_scope='partial' where id=2",
		"update market_ingest.daily_revision_row set payload=payload||'{\"list_status\":\"L\"}' where object_code='600001.SH'",
		"update security set listing_date='2003-01-02' where stock_code='600001'",
		"insert into market_ingest.daily_revision_row select * from market_ingest.daily_revision_row where revision_id=2 and object_code='600001.SH'",
	} {
		if threeVenuePreview(t, 3, retired+change, true).Ready {
			t.Fatal("ambiguous delisting", change)
		}
	}
	old := venuePreview(t, WithFrozenVenues(t.Context(), &replaydata.Sessions{VenueVersion: 2}), 3, retired, true, nil, 1)
	if old.Missing != 1 {
		t.Fatal("changed v2 delisting")
	}
}

func TestSessionArchive(t *testing.T) {
	t.Setenv("QL_RETIRED_SHA", "fixture")
	original := loadHaltBook
	t.Cleanup(func() { loadHaltBook = original })
	book := replaydata.RetiredBook{"000001": {First: "2001-01-01", Bars: map[string]replaydata.RetiredQuote{
		"2025-11-06": {Status: "dual", Close: 10}, "2025-11-07": {Status: "dual", Close: 10},
	}}}
	loadHaltBook = func(string) (replaydata.RetiredBook, error) { return book, nil }
	const base = haltFixture
	c := threeVenuePreview(t, 3, base, true)
	if c.Missing != 0 || c.Suspended != 2 || c.SessionsProof.Halts["000001"]["2025-11-07"].ID != 4 {
		t.Errorf("continuous dual halts: suspended=%d missing=%d", c.Suspended, c.Missing)
	}
	if c.SessionsProof.HaltArchiveSHA != "fixture" || !c.SessionsProof.Halts["000001"]["2025-11-06"].Archive {
		t.Fatal("missing archive binding")
	}
	rebuilt := venuePreview(t, WithFrozenVenues(t.Context(), c.SessionsProof), 3, base, true, nil, 1)
	revised := threeVenuePreview(t, 3, base+"update market_ingest.daily_revision set id=8 where id=3;update market_ingest.daily_revision_row set revision_id=8 where revision_id=3", true)
	if rebuilt.Fingerprint != c.Fingerprint || revised.Fingerprint == c.Fingerprint || revised.Missing != 0 {
		t.Fatal("unexpected frozen evidence digest")
	}
	for _, change := range []string{
		"insert into market_ingest.daily_revision(id,dataset,trade_date) values(8,'daily','2025-11-06');insert into market_ingest.daily_revision_row values(8,'000001.SZ','{}')",
		"delete from market_ingest.daily_revision_row where revision_id=3",
		"insert into market_ingest.daily_revision_row values(3,'000001.SZ','{\"suspend_type\":\"R\"}')",
		"update market_ingest.daily_revision_row set payload=payload||'{\"suspend_timing\":\"10:00\"}' where revision_id=3",
		"insert into market_ingest.daily_revision(id,dataset,trade_date,withdrawn) values(5,'suspend_d','2025-11-06',true)",
		"update market_ingest.daily_revision set revision_scope='partial' where id=3",
		"update market_bar set close_price=9 where stock_code='000001'",
		"insert into bao_history_v1.latest values('sz.000001','2025-11-06',1,null,false,'CONFLICT',true,true,'{}')",
	} {
		if x := threeVenuePreview(t, 3, base+change, true); x.Missing != 2 || x.Suspended != 0 {
			t.Fatal("broken chain accepted", change, x.Missing, x.Suspended)
		}
	}
	old := venuePreview(t, WithFrozenVenues(t.Context(), &replaydata.Sessions{VenueVersion: 2}), 3, base, true, nil, 1)
	if old.Missing != 2 {
		t.Fatal("changed v2 halts")
	}
	book["000001"].Bars["2025-11-06"] = replaydata.RetiredQuote{Status: "single", Close: 10}
	if threeVenuePreview(t, 3, base, true).Missing != 2 {
		t.Fatal("single source accepted")
	}
}

const haltFixture = `create schema bao_history_v1;
 create table bao_history_v1.listings(symbol text,ipo date);
 insert into bao_history_v1.listings values ('sz.000001','2001-01-01');
 create table bao_history_v1.latest(symbol text,trade_date date,id bigint,bar jsonb,is_index bool,verdict text,gap bool,trading bool,evidence jsonb);
 delete from market_bar where stock_code='000001';
 insert into trading_calendar values('2025-11-05',true);
 insert into market_bar values('000001','2025-11-05','day',10,10,10,10,120,1200,1,'tushare-daily-raw-v1');
 insert into market_ingest.daily_revision(id,dataset,trade_date) values(3,'suspend_d','2025-11-06'),(4,'suspend_d','2025-11-07');
 insert into market_ingest.daily_revision_row select id,'000001.SZ',jsonb_build_object('ts_code','000001.SZ','trade_date',to_char(trade_date,'YYYYMMDD'),'suspend_type','S') from market_ingest.daily_revision where dataset='suspend_d';`

func TestSessionChain(t *testing.T) {
	t.Setenv("QL_RETIRED_SHA", "fixture")
	original := loadHaltBook
	t.Cleanup(func() { loadHaltBook = original })
	bars := map[string]replaydata.RetiredQuote{}
	loadHaltBook = func(string) (replaydata.RetiredBook, error) {
		return replaydata.RetiredBook{"000001": {First: "2001-01-01", Bars: bars}}, nil
	}
	const factors = `
 insert into trading_calendar values('2025-11-04',true);
 insert into market_ingest.daily_revision(id,dataset,trade_date) values(5,'suspend_d','2025-11-05');
 insert into market_ingest.daily_revision_row values(5,'000001.SZ','{"ts_code":"000001.SZ","trade_date":"20251105","suspend_type":"S"}');
 insert into market_ingest.daily_revision(id,dataset,trade_date) select 200+extract(day from trade_date),'daily',trade_date from trading_calendar;
 insert into market_ingest.daily_revision(id,dataset,trade_date) select 100+extract(day from trade_date),'adj_factor',trade_date from trading_calendar;
 insert into market_ingest.daily_revision_row select id,'000001.SZ',jsonb_build_object('ts_code','000001.SZ','trade_date',to_char(trade_date,'YYYYMMDD'),'adj_factor',1) from market_ingest.daily_revision where dataset='adj_factor';`
	const before = haltFixture + factors + `update market_bar set trade_date='2025-11-04' where stock_code='000001';`
	const observed = haltFixture + factors + `
 insert into bao_history_v1.latest select 'sz.000001',trade_date,id+10,'["10","10","10","10",null,null]',false,
 case id when 3 then 'HALT_MATCH' else 'HALT_OBSERVED' end,true,false,
 jsonb_build_object('source','baostock','adjustflag','3','previous_close',case id when 3 then '10' end,
 'reference',jsonb_build_object('suspend_d',jsonb_build_object('suspend_type','S'),'revision_ids',jsonb_build_object('suspend_d',id)))
 from market_ingest.daily_revision where id in(3,4);`
	for _, d := range []string{"2025-11-05", "2025-11-06", "2025-11-07"} {
		bars[d] = replaydata.RetiredQuote{Status: "dual", Close: 10}
	}
	x := threeVenuePreview(t, 3, before, true)
	if x.Missing != 0 || x.Suspended != 2 || x.SessionsProof.Count() != 2 || x.WarmupStart != "2025-11-06" {
		t.Errorf("cross-boundary coverage missing=%d halted=%d frozen=%d", x.Missing, x.Suspended, x.SessionsProof.Count())
	}
	recheck := venuePreview(t, WithFrozenVenues(t.Context(), x.SessionsProof), 3, before, true, nil, 1)
	revised := threeVenuePreview(t, 3, before+"update market_ingest.daily_revision set id=500 where id=5;update market_ingest.daily_revision_row set revision_id=500 where revision_id=5", true)
	if x.SessionsProof.Halts["000001"]["2025-11-06"].ChainProof == "" || x.Fingerprint != recheck.Fingerprint || revised.Missing != 0 || revised.Fingerprint == x.Fingerprint {
		t.Fatal("pre-warmup evidence was not bound")
	}
	for _, change := range []string{
		"delete from market_ingest.daily_revision_row where revision_id=5",
		"insert into market_ingest.daily_revision_row values(5,'000001.SZ','{\"suspend_type\":\"R\"}')",
		"update market_ingest.daily_revision set withdrawn=true where id=105",
		"update market_ingest.daily_revision_row set payload=payload||'{\"adj_factor\":1.00001}' where revision_id=105",
	} {
		if threeVenuePreview(t, 3, before+change, true).Missing != 2 {
			t.Fatal("invalid prior evidence", change)
		}
	}
	old := WithFrozenVenues(t.Context(), &replaydata.Sessions{VenueVersion: 3})
	if venuePreview(t, old, 3, before, true, nil, 1).Missing != 2 {
		t.Fatal("changed v3")
	}
	clear(bars)
	t.Setenv("QL_RETIRED_SHA", "")
	y := threeVenuePreview(t, 3, observed, true)
	if y.Missing != 0 || y.Suspended != 2 || y.SessionsProof.Halts["000001"]["2025-11-07"].ID != 14 {
		t.Errorf("observed chain missing=%d halted=%d", y.Missing, y.Suspended)
	}
	if venuePreview(t, old, 3, observed, true, nil, 1).Missing != 1 {
		t.Fatal("changed v3 observations")
	}
	for _, change := range []string{
		"update market_ingest.daily_revision set revision_scope='partial' where id=107",
		"insert into market_ingest.daily_revision_row values(207,'000001.SZ','{}')",
		"update bao_history_v1.latest set trading=true where id=14",
		"update bao_history_v1.latest set bar='[10,10,10,10,1,0]' where id=14",
		"update bao_history_v1.latest set verdict='CONFLICT' where id=14",
		"update market_ingest.daily_revision_row set payload=payload||'{\"adj_factor\":0.99999}' where revision_id=107",
		"insert into market_ingest.daily_revision_row values(4,'000001.SZ','{\"suspend_type\":\"R\"}')",
		"update market_ingest.daily_revision set withdrawn=true where id=4",
		"update market_ingest.daily_revision_row set payload=payload||'{\"suspend_type\":\"R\"}' where revision_id=3",
		"update bao_history_v1.latest set evidence=jsonb_set(evidence,'{reference,revision_ids,suspend_d}','9') where id=14",
	} {
		if threeVenuePreview(t, 3, observed+change, true).Missing == 0 {
			t.Fatal("unsupported chain", change)
		}
	}
}
