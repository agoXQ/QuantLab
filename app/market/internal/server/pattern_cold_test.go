package server

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/agoXQ/QuantLab/app/market/domain/pattern"
	store "github.com/agoXQ/QuantLab/app/market/infrastructure/postgres/patternstore"
	"github.com/agoXQ/QuantLab/app/market/pb"
)

func TestDaoSparseHistory(t *testing.T) {
	db := daoFixture(t)
	execSQL(t, db, "delete from market_ingest.daily_price where ts_code='000001.SZ' and trade_date<'2026-03-21'")
	execSQL(t, db, "delete from market_ingest.daily_revision where id=110")
	ctx := context.Background()
	tx, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	s := store.Snapshot{Tx: tx, FactorSource: "daoshare"}
	if err = s.Ready(ctx); err != nil {
		t.Fatal(err)
	}
	rows, err := s.Read(ctx, s.Date, 49, []string{"000001"}, "688017")
	if err != nil || len(rows) != 1 || len(rows[0].Quotes) != 1 {
		t.Fatal(err, len(rows))
	}
	var scans int
	if err = tx.QueryRow("select idx_scan from pg_stat_xact_user_tables where relid='market_ingest.daily_price'::regclass").Scan(&scans); err != nil {
		t.Fatal(err)
	}
	if _, err = s.Read(ctx, s.Date, 79, []string{"000002"}, "688017"); err != store.ErrMissing {
		t.Fatal("real gap must fail", err)
	}
	if scans > 8 {
		t.Fatalf("new listing probed %d index ranges", scans)
	}
}

func TestDaoPreheat(t *testing.T) {
	db := daoFixture(t)
	s := NewPatternServer(db)
	warm, ok := any(s).(interface{ WarmPattern(context.Context) error })
	if !ok {
		t.Fatal("no public window preload")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := warm.WarmPattern(ctx); err != nil {
		t.Fatal(err)
	}
	// Make any fresh factor read fail without changing the publication key.
	execSQL(t, db, "alter table market_ingest.daily_revision_row rename to hidden_rows")
	tx, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	snap := store.Snapshot{Tx: tx, Cache: &s.cache, FactorSource: "daoshare"}
	if err = snap.Ready(ctx); err != nil {
		t.Fatal(err)
	}
	for _, n := range []int{49, 29, 79} {
		list, e := snap.Read(ctx, snap.Date, n, nil, "688017")
		if e != nil || len(list) != 53 || len(list[0].Quotes) != n || store.Day(list[0].Quotes[n-1].Day) != snap.Date {
			t.Fatal(n, e)
		}
	}
}

// A statement timestamp is constant across one round trip. Record only the
// reference symbol so the test counts statements rather than returned rows.
func TestDaoDenseBatches(t *testing.T) {
	db := daoFixture(t)
	execSQL(t, db, `insert into security select lpad(i::text,6,'0'),'Dense','SZSE',null,null,'CN','STOCK' from generate_series(100,660)i;
 insert into market_ingest.daily_price select p.source,p.dataset,p.trade_date,s.stock_code||'.SZ',p.open,p.high,p.low,p.close,p.vol from market_ingest.daily_price p cross join security s where p.ts_code='000001.SZ' and s.stock_name='Dense';
 update market_ingest.batch set row_count=615;update market_ingest.daily_revision set row_count=615 where dataset='daily';
 update market_ingest.daily_price set vol=0 where ts_code='000002.SZ' and trade_date='2026-03-01';
 update market_ingest.daily_revision_row set payload=jsonb_build_object('adj_factor','outside_requested_window') where object_code='000002.SZ' and revision_id=110;
 create temp table probes(stamp timestamptz);
 create function market_ingest.probe(text,numeric) returns numeric language plpgsql volatile as $$
 begin if $1='688017.SH' then insert into probes values(statement_timestamp());end if;return $2;end $$;
 alter table market_ingest.daily_price rename to actual;
 create view market_ingest.daily_price as select source,dataset,trade_date,ts_code,market_ingest.probe(ts_code,open) as open,high,low,close,vol from market_ingest.actual;`)
	ctx := context.Background()
	tx, e := db.BeginTx(ctx, nil)
	if e != nil {
		t.Fatal(e)
	}
	defer tx.Rollback()
	snap := store.Snapshot{Tx: tx, FactorSource: "daoshare"}
	if e = snap.Ready(ctx); e != nil {
		t.Fatal(e)
	}
	list, e := snap.Read(ctx, snap.Date, 49, nil, "000001")
	if e != nil || len(list) != 614 {
		t.Fatal(e, len(list))
	}
	var n int
	if e = tx.QueryRow("select count(distinct stamp) from probes").Scan(&n); e != nil {
		t.Fatal(e)
	}
	if n == 0 || n > 8 {
		t.Fatalf("49 days used %d queries", n)
	}
}

// This probe only invokes public, read-only pattern operations. Refuse any
// connection whose default transaction mode permits writes.
func TestPatternColdProbe(t *testing.T) {
	dsn := os.Getenv("PATTERN_COLD_DSN")
	if dsn == "" {
		t.Skip("dedicated read-only probe")
	}
	db, e := sql.Open("postgres", dsn)
	if e != nil {
		t.Fatal("open")
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	var ro string
	if e = db.QueryRow("show transaction_read_only").Scan(&ro); e != nil || ro != "on" {
		t.Fatal("read-only connection required")
	}
	s := NewPatternServer(db)
	ctx, cancel := context.WithTimeout(context.Background(), 85*time.Second)
	defer cancel()
	var cold []byte
	var timings, previews []time.Duration
	codes := []string{"688017", "600000", "600004", "600006", "600007", "600008", "600009", "600010", "600011", "600012", "600015", "600016", "600017", "600018", "600019", "600020", "600021", "600022", "600023", "600025", "600026", "600027", "600028", "600029", "600030", "600031", "600032", "600033", "600035", "600036", "600037"}
	for i, code := range append([]string{"688017"}, codes...) {
		if i == 1 {
			begin := time.Now()
			w, stop := context.WithTimeout(ctx, 30*time.Second)
			err := s.WarmPattern(w)
			stop()
			t.Log("warm", time.Since(begin), err)
			if err != nil {
				t.FailNow()
			}
		}
		p := &pb.PatternPreview{StockCode: code}
		begin := time.Now()
		r, err := s.Preview(ctx, p)
		if err != nil {
			t.Fatal(err)
		}
		var v daoResult
		if json.Unmarshal(r.Json, &v) != nil || len(v.Reference.Bars) < 49 {
			t.Fatal("preview")
		}
		if i > 1 {
			previews = append(previews, time.Since(begin))
		}
		if i == 0 {
			t.Log("preview", time.Since(begin))
		}
		b := v.Reference.Bars
		q := &pb.PatternQuery{Preview: p, Revision: v.Revision, Start: b[len(b)-30].Date, End: b[len(b)-1].Date, Weights: pattern.Default, Universe: "all", MinScore: 85}
		begin = time.Now()
		result, err := s.Screen(ctx, q)
		elapsed := time.Since(begin)
		if err != nil {
			t.Fatal(elapsed, err)
		}
		var a daoResult
		if json.Unmarshal(result.Json, &a) != nil || a.Valid < 5000 || a.Scanned < 5000 {
			t.Fatal("coverage")
		}
		if i == 0 {
			cold = result.Json
			t.Log("cold", elapsed, a.Scanned, a.Valid, a.Excluded, a.Hits)
			if elapsed > 3*time.Second {
				t.Error("cold over 3s")
			}
			continue
		}
		if i == 1 {
			watch := &pb.PatternQuery{Preview: p, Revision: v.Revision, Start: q.Start, End: q.End, Weights: pattern.Default, Universe: "watchlist", GuestCodes: codes[1:11], MinScore: 85}
			start := time.Now()
			w, err := s.Screen(ctx, watch)
			var sample daoResult
			if err != nil || json.Unmarshal(w.Json, &sample) != nil || sample.Scanned != 10 {
				t.Fatal("watchlist", err)
			}
			t.Log("watchlist 10", time.Since(start))
			if !bytes.Equal(cold, result.Json) {
				t.Fatal("cached result differs")
			}
			continue
		}
		timings = append(timings, elapsed)
		t.Log("sample", i-1, "preview", previews[len(previews)-1], "screen", elapsed)
	}
	slices.Sort(previews)
	t.Log("preview P95", previews[28])
	slices.Sort(timings)
	t.Log("30 distinct warm P95", timings[28], "max", timings[29])
	if timings[28] > 3*time.Second {
		t.Error("P95 over 3s")
	}
}
