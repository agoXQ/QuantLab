package postgres

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"fmt"
	"time"

	"github.com/agoXQ/QuantLab/app/market/application/dailysync"
	"github.com/agoXQ/QuantLab/app/market/domain/calendar"
	"github.com/agoXQ/QuantLab/app/market/domain/marketbar"
	"github.com/agoXQ/QuantLab/app/market/domain/security"
)

// DailySyncStore shares the market service schema and commits checkpoints with
// the corresponding bars. The dedicated connection owns the session lock.
type DailySyncStore struct {
	db   *sql.DB
	lock *sql.Conn
}

func NewDailySyncStore(ctx context.Context, db *sql.DB) (*DailySyncStore, error) {
	conn, err := db.Conn(ctx)
	if err != nil {
		return nil, err
	}
	var locked bool
	if err = conn.QueryRowContext(ctx, `SELECT pg_try_advisory_lock(734819204)`).Scan(&locked); err != nil {
		conn.Close()
		return nil, err
	}
	if !locked {
		conn.Close()
		return nil, fmt.Errorf("another market sync is running")
	}
	s := &DailySyncStore{db: db, lock: conn}
	if err = EnsureSchema(ctx, db); err != nil {
		s.Close()
		return nil, err
	}
	_, err = db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS market_sync_day (
 dataset TEXT NOT NULL, trade_date DATE NOT NULL, bar_count INTEGER NOT NULL,
 completed_at TIMESTAMPTZ NOT NULL DEFAULT NOW(), PRIMARY KEY(dataset,trade_date))`)
	if err != nil {
		s.Close()
		return nil, err
	}
	return s, nil
}

func (s *DailySyncStore) Close() {
	// Discard the physical connection rather than returning a possibly locked
	// session to the pool when cancellation or network errors prevent unlocking.
	_ = s.lock.Raw(func(any) error { return driver.ErrBadConn })
	_ = s.lock.Close()
}

func (s *DailySyncStore) Completed(ctx context.Context, date time.Time) (bool, error) {
	var done bool
	err := s.lock.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM market_sync_day WHERE dataset=$1 AND trade_date=$2)`, dailysync.Version, date).Scan(&done)
	return done, err
}
func (s *DailySyncStore) SaveMaster(ctx context.Context, secs []*security.Security, days []calendar.TradingDay) error {
	for _, sec := range secs {
		sec.Normalize()
	}
	if err := NewSecurityRepository(s.db).BulkUpsert(ctx, secs); err != nil {
		return err
	}
	return NewCalendarRepository(s.db).BulkUpsert(ctx, days)
}
func (s *DailySyncStore) SaveDay(ctx context.Context, date time.Time, bars []*marketbar.MarketBar) error {
	if len(bars) == 0 {
		return fmt.Errorf("cannot checkpoint an empty trading date")
	}
	tx, err := s.lock.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	// First publication makes this dataset the latest; subsequent refreshes do
	// not pretend that mutable data is a new immutable snapshot.
	_, err = tx.ExecContext(ctx, `INSERT INTO data_version(version,description) VALUES($1,$2) ON CONFLICT(version) DO NOTHING`, dailysync.Version, "Mutable Tushare daily dataset; not a frozen backtest snapshot")
	if err != nil {
		return err
	}
	stmt, err := tx.PrepareContext(ctx, `INSERT INTO market_bar(stock_code,trade_date,period,open_price,high_price,low_price,close_price,volume,amount,adj_factor,data_version)
 VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)
 ON CONFLICT(stock_code,trade_date,period,data_version) DO UPDATE SET
 open_price=EXCLUDED.open_price,high_price=EXCLUDED.high_price,low_price=EXCLUDED.low_price,close_price=EXCLUDED.close_price,
 volume=EXCLUDED.volume,amount=EXCLUDED.amount,adj_factor=EXCLUDED.adj_factor`)
	if err != nil {
		return err
	}
	defer stmt.Close()
	for _, b := range bars {
		if b == nil || !b.TradeDate.Equal(date) || b.DataVersion != dailysync.Version {
			return fmt.Errorf("invalid daily batch")
		}
		if _, err = stmt.ExecContext(ctx, b.StockCode, b.TradeDate, string(b.Period), b.Open, b.High, b.Low, b.Close, b.Volume, b.Amount, b.AdjFactor, b.DataVersion); err != nil {
			return err
		}
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO market_sync_day(dataset,trade_date,bar_count) VALUES($1,$2,$3)
 ON CONFLICT(dataset,trade_date) DO UPDATE SET bar_count=EXCLUDED.bar_count,completed_at=NOW()`, dailysync.Version, date, len(bars))
	if err != nil {
		return err
	}
	return tx.Commit()
}
