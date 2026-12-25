package server

import (
	"context"
	"database/sql"
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/agoXQ/QuantLab/app/market/domain/pattern"
	"github.com/agoXQ/QuantLab/app/market/pb"
	"google.golang.org/grpc/metadata"
)

func TestPatternDatabase(t *testing.T) {
	dsn := os.Getenv("PATTERN_TEST_DSN")
	if dsn == "" {
		t.Skip("set PATTERN_TEST_DSN for temporary PostgreSQL tables")
	}
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	_, err = db.Exec(`
 CREATE TEMP TABLE security AS SELECT lpad(i::text,6,'0') stock_code,'Name' stock_name,'CN' market,'STOCK' asset_type,NULL::date listing_date,NULL::date delisting_date FROM generate_series(1,53)i;
 CREATE TEMP TABLE market_bar AS SELECT stock_code,date '2026-01-01'+i trade_date,'day' period,10 open_price,11 high_price,9 low_price,10 close_price,10 volume,'tushare-daily-raw-v1' data_version FROM security CROSS JOIN generate_series(0,50)i;
 CREATE TEMP TABLE market_adjustment_factor AS SELECT stock_code,trade_date,CASE WHEN trade_date<'2026-01-10' THEN 1 ELSE 2 END adj_factor FROM market_bar;
 CREATE TEMP TABLE market_sync_day AS SELECT DISTINCT trade_date,data_version dataset,53 bar_count FROM market_bar WHERE trade_date<'2026-02-20';
 CREATE TEMP TABLE market_factor_day AS SELECT trade_date FROM market_sync_day;
 CREATE INDEX ON market_bar(stock_code,trade_date);
 CREATE INDEX ON market_adjustment_factor(stock_code,trade_date);
 `)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	s := NewPatternServer(db)
	s.FactorSource = "tushare" // Explicit legacy fixture, never the formal default.
	p := &pb.PatternPreview{StockCode: "000001"}
	prev, err := s.Preview(ctx, p)
	if err != nil {
		t.Fatal(err)
	}
	var data struct {
		Revision             string
		Reference            window
		Items                []match
		Hits, Valid, Scanned int
		Excluded             map[string]int
	}
	if err = json.Unmarshal(prev.Json, &data); err != nil {
		t.Fatal(err)
	}
	b := data.Reference.Bars
	if len(b) != 50 || b[0].Close != 5 {
		t.Fatal(b)
	}
	q := &pb.PatternQuery{Preview: p, Revision: data.Revision, Start: b[20].Date, End: b[49].Date, Weights: pattern.Default, MinScore: 100, Universe: "all"}
	run := func() {
		res, err := s.Screen(ctx, q)
		if err != nil {
			t.Fatal(err)
		}
		if err = json.Unmarshal(res.Json, &data); err != nil {
			t.Fatal(err)
		}
	}
	run()
	if len(data.Items) != 50 || data.Items[0].Code != "000002" || data.Hits != 52 {
		t.Fatal(data.Hits)
	}
	_, err = db.Exec("DELETE FROM pg_temp.market_adjustment_factor WHERE stock_code='000002'; UPDATE pg_temp.market_bar SET volume=0 WHERE stock_code='000003' AND trade_date='2026-02-19'")
	if err != nil {
		t.Fatal(err)
	}
	run()
	if data.Valid != 50 || data.Excluded["factor"] != 1 || data.Excluded["suspended"] != 1 {
		t.Fatal(data.Excluded)
	}
	q.Universe = "watchlist"
	q.GuestCodes = []string{"000004", "000004", "000001"}
	run()
	if data.Hits != 1 {
		t.Fatal(data.Hits)
	}
	ctx = metadata.NewIncomingContext(ctx, metadata.Pairs("x-user-id", "1"))
	q.Universe = "all"
	q.Revision = "changed"
	if _, err := s.Screen(ctx, q); err == nil {
		t.Fatal("stale accepted")
	}

	s.FactorSource = "baostock"
	if _, err = s.Preview(ctx, p); err == nil {
		t.Fatal("missing snapshot fell back to Tushare")
	}
	_, err = db.Exec(`
 create temp table pattern_current as select 'tushare-daily-raw-v1' dataset,'a' snapshot;
 create temp table pattern_batch as select 'a' snapshot,date '2026-02-19' trade_date,53 total,52 covered,'baostock-fore-v3' algorithm,'tushare-daily-raw-v1' dataset;
 create temp table pattern_interval as select stock_code, date '2026-01-01' starts, date '2026-01-10' ends,0.8 factor from security where stock_code<>'000002'
 union all select stock_code,date '2026-01-10',date '2026-02-20',1 from security where stock_code<>'000002';
 alter table pattern_interval add column snapshot text default 'a';
 create temp table pattern_proof(snapshot text,stock_code text,trade_date date,o numeric,h numeric,l numeric,c numeric);
 create temp table pattern_coverage as select 'a' snapshot,stock_code,false reconciled from security;
 `)
	if err != nil {
		t.Fatal(err)
	}
	prev, err = s.Preview(ctx, p)
	if err != nil {
		t.Fatal(err)
	}
	var meta struct {
		Covered   int
		Snapshot  string
		Reference window
		Revision  string
	}
	if err = json.Unmarshal(prev.Json, &meta); err != nil || meta.Covered != 52 || meta.Snapshot != "a" || meta.Reference.Bars[0].Close != 8 || meta.Reference.Bars[9].Close != 10 {
		t.Fatal(err, meta.Covered, meta.Snapshot)
	}
	q.Revision = meta.Revision
	run()
	if data.Valid != 50 || data.Excluded["factor"] != 1 {
		t.Fatal(data.Valid, data.Excluded)
	}
	_, err = db.Exec("update pg_temp.pattern_current set snapshot='b';update pg_temp.pattern_batch set snapshot='b';update pg_temp.pattern_interval set snapshot='b';update pg_temp.pattern_coverage set snapshot='b'")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.Screen(ctx, q); err == nil || !strings.Contains(err.Error(), "刷新预览") {
		t.Fatal("changed snapshot", err)
	}
	if _, err = db.Exec("update pg_temp.pattern_coverage set reconciled=true"); err != nil {
		t.Fatal(err)
	}
	if _, err = s.Preview(ctx, p); err == nil {
		t.Fatal("missing proof accepted")
	}
}
