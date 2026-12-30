package postgres

import (
	"context"
	"database/sql"
	"os"
	"testing"
	"time"

	"github.com/agoXQ/QuantLab/app/market/application/dailysync"
	"github.com/agoXQ/QuantLab/app/market/domain/marketbar"
	"github.com/agoXQ/QuantLab/app/market/domain/valueobject"
	_ "github.com/lib/pq"
)

// Run only against a disposable database; this test removes its sync dataset.
func TestDailySyncPostgresAcceptance(t *testing.T) {
	dsn := os.Getenv("MARKET_SYNC_TEST_DSN")
	if dsn == "" {
		t.Skip("set MARKET_SYNC_TEST_DSN to a disposable PostgreSQL database")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(4)
	s, err := NewDailySyncStore(ctx, db)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if s != nil {
			s.Close()
		}
	}()
	_, err = db.ExecContext(ctx, `DELETE FROM market_sync_day WHERE dataset=$1;`, dailysync.Version)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.ExecContext(ctx, `DELETE FROM market_bar WHERE data_version=$1`, dailysync.Version); err != nil {
		t.Fatal(err)
	}
	if other, err := NewDailySyncStore(ctx, db); err == nil {
		other.Close()
		t.Fatal("second process acquired lock")
	}
	if _, err = db.ExecContext(ctx, `DELETE FROM market_sync_request_budget`); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if err = s.ReserveRequest(ctx, 2); err != nil {
			t.Fatal(err)
		}
	}
	if err = s.ReserveRequest(ctx, 2); err == nil {
		t.Fatal("daily budget not enforced")
	}
	d, _ := time.Parse("2006-01-02", "2026-11-13")
	b := &marketbar.MarketBar{StockCode: "600000", TradeDate: d, Period: valueobject.PeriodDay, Open: 10, High: 12, Low: 9, Close: 11, Volume: 125, Amount: 2500, AdjFactor: 0, DataVersion: dailysync.Version}
	bad := *b
	bad.TradeDate = d.AddDate(0, 0, 1)
	if err = s.SaveDay(ctx, d, []*marketbar.MarketBar{b, &bad}); err == nil {
		t.Fatal("expected transaction failure")
	}
	var count int
	if err = db.QueryRowContext(ctx, `SELECT COUNT(*) FROM market_bar WHERE data_version=$1`, dailysync.Version).Scan(&count); err != nil || count != 0 {
		t.Fatal("partial transaction committed", count, err)
	}
	if done, err := s.Completed(ctx, d); err != nil || done {
		t.Fatal("failed date marked complete", err)
	}
	for i := 0; i < 2; i++ {
		if err = s.SaveDay(ctx, d, []*marketbar.MarketBar{b}); err != nil {
			t.Fatal(err)
		}
	}
	if done, err := s.Completed(ctx, d); err != nil || !done {
		t.Fatal("missing checkpoint", err)
	}
	bars, err := NewMarketBarRepository(db).Range(ctx, marketbar.RangeQuery{StockCode: "600000", Period: valueobject.PeriodDay, DataVersion: dailysync.Version, Range: valueobject.DateRange{Start: d, End: d}})
	if err != nil || len(bars) != 1 || bars[0].AdjFactor != 0 || bars[0].Volume != 125 {
		t.Fatal("market query incompatible or duplicate rows", bars, err)
	}
	b.Close = 10.5
	if err = s.SaveDay(ctx, d, []*marketbar.MarketBar{b}); err != nil {
		t.Fatal(err)
	}
	bars, err = NewMarketBarRepository(db).Range(ctx, marketbar.RangeQuery{StockCode: "600000", Period: valueobject.PeriodDay, DataVersion: dailysync.Version})
	if err != nil || len(bars) != 1 || bars[0].Close != 10.5 {
		t.Fatal("correction not applied", err)
	}
	s.Close()
	s = nil
	next, err := NewDailySyncStore(ctx, db)
	if err != nil {
		t.Fatal("lock not released", err)
	}
	if err = next.ReserveRequest(ctx, 2); err == nil {
		t.Fatal("daily budget reset after reconnect")
	}
	next.Close()
}

func TestDailySyncImmediateHandoff(t *testing.T) {
	dsn := os.Getenv("MARKET_SYNC_TEST_DSN")
	if dsn == "" {
		t.Skip("dedicated test database required")
	}
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	for i := 0; i < 20; i++ {
		s, err := NewDailySyncStore(ctx, db)
		if err != nil {
			t.Fatalf("handoff %d: %v", i, err)
		}
		if other, err := NewDailySyncStore(ctx, db); err == nil {
			other.Close()
			s.Close()
			t.Fatal("concurrent sync admitted")
		}
		s.Close()
	}
}
