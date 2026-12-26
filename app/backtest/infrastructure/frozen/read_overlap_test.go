package frozen

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"runtime"
	"sync"
	"testing"
	"time"

	m "github.com/agoXQ/QuantLab/app/backtest/domain/marketdata"
	vo "github.com/agoXQ/QuantLab/app/backtest/domain/valueobject"
	adapter "github.com/agoXQ/QuantLab/app/backtest/infrastructure/marketdata"
	pg "github.com/agoXQ/QuantLab/app/market/infrastructure/postgres"
	mp "github.com/agoXQ/QuantLab/app/market/pb"
	"github.com/agoXQ/QuantLab/pkg/replaymetrics"
)

type pauseFirstRow struct {
	*daySpool
	once          sync.Once
	ready, resume chan struct{}
}

func (s *pauseFirstRow) StoreDay(c string, d int, text string) error {
	s.once.Do(func() { close(s.ready); <-s.resume })
	return s.daySpool.StoreDay(c, d, text)
}

func TestOverlappingMarketReads(t *testing.T) {
	dsn := os.Getenv("COVERAGE_SCAN_TEST_DSN")
	if dsn == "" {
		t.Skip("requires isolated Postgres")
	}
	ctx, stop := context.WithTimeout(t.Context(), 20*time.Second)
	defer stop()
	connect := func() *sql.DB {
		db, err := sql.Open("postgres", dsn)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { db.Close() })
		db.SetMaxOpenConns(1)
		if _, err = db.ExecContext(ctx, `
 CREATE TEMP TABLE security(id bigint,stock_code varchar(32) UNIQUE,listing_date date,delisting_date date,exchange text);
 CREATE TEMP TABLE trading_calendar(trade_date date PRIMARY KEY,is_open bool);
 CREATE TEMP TABLE market_bar(stock_code varchar(32),trade_date date,period varchar(8),open_price numeric(20,6),
 high_price numeric(20,6),low_price numeric(20,6),close_price numeric(20,6),volume bigint,amount numeric(20,4),
 adj_factor numeric(20,6),data_version varchar(32),UNIQUE(stock_code,trade_date,period,data_version));
 INSERT INTO security SELECT i,lpad(i::text,6,'0'),'2024-08-07',null,'SZSE' FROM generate_series(1,1000)i;
 INSERT INTO trading_calendar SELECT date '2024-01-01'+n,true FROM generate_series(0,219)n;
 INSERT INTO market_bar SELECT stock_code,'2024-08-07','day',10,11,9,10,100,1000,1,'trial' FROM security`); err != nil {
			t.Fatal(err)
		}
		return db
	}
	pool := make([]string, 1000)
	for i := range pool {
		pool[i] = fmt.Sprintf("%06d", i+1)
	}
	q := &mp.CoverageRequest{Codes: pool, Start: "2024-01-01", End: "2024-08-07", DataVersion: "trial"}
	a, b, ordinary := connect(), connect(), connect()
	open := func(db *sql.DB) *sql.Tx {
		tx, err := db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { tx.Rollback() })
		return tx
	}
	ta, tb := open(a), open(b)
	active, c := replaymetrics.Observe(replaymetrics.WithTrial(ctx, "raw"))
	one, cancel := context.WithCancel(active)
	defer cancel()
	raw, err := newDaySpool(pool, q.End)
	if err != nil {
		t.Fatal(err)
	}
	defer raw.file.Close()
	s := &pauseFirstRow{daySpool: raw, ready: make(chan struct{}), resume: make(chan struct{})}
	release := sync.OnceFunc(func() { close(s.resume) })
	defer release()
	done := make(chan error, 1)
	go func() { _, e := pg.PreviewWithRows(one, a, ta, q, true, s); done <- e }()
	select {
	case <-s.ready:
	case e := <-done:
		t.Fatal("never acquired", e)
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	r := new(reader)
	end := r.BeginWindowReuse()
	defer end()
	r.window.begin(active)
	if !r.window.reserve(readerLimit) {
		t.Fatal("independent reader budget starved")
	}
	day, _ := time.Parse(time.DateOnly, q.End)
	provider := adapter.NewFromMarketServiceWithBars(nil, pg.NewMarketBarRepository(ordinary), "none")
	out, e := provider.LoadBars(active, m.BarsRequest{StockCodes: pool, Range: vo.DateRange{Start: day, End: day}, DataVersion: "trial"})
	if e != nil || len(out[pool[0]]) != 1 {
		t.Fatal(e)
	}
	p, e := Prepare(active, b, tb, q, true)
	if e != nil {
		t.Fatal(e)
	}
	defer p.Close()
	v := c.Snapshot()
	cancel()
	release()
	if e = <-done; e == nil {
		t.Fatal("partial group accepted")
	}
	if v["source_path_raw"] != 1 || v["source_path_packed"] != 1 || v["source_reject_budget"] != 1 || v["source_raw_reserved"] > 8<<20 || v["source_raw_reserved"] == 0 || v["source_raw_released"] != 0 || v["cache_live_bytes"] != readerLimit || v["ordinary_filled"] != 8 || v["stage_file_live_bytes"] == 0 || !p.Coverage.Ready {
		t.Fatalf("overlap not bounded or corrupt: %v", v)
	}
	runtime.KeepAlive(out)
	p.Close()
	end()
	v = c.Snapshot()
	if v["source_raw_released"] != v["source_raw_reserved"] || v["stage_file_live_bytes"] != 0 || v["cache_live_bytes"] != 0 || v["source_completed"] != 1 || v["source_invalid"] != 1 || processWindows.used.Load() != 0 {
		t.Fatalf("leaked reservation: %v", v)
	}
}
