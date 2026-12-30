package postgres

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"fmt"
	"time"

	"github.com/agoXQ/QuantLab/app/market/application/dailysync"
	"github.com/agoXQ/QuantLab/app/market/domain/marketbar"
)

const dailySyncLockID int64 = 734819204

// DailySyncStore shares the market service schema and commits checkpoints with
// the corresponding bars. The dedicated connection owns the session lock.
type DailySyncStore struct {
	lock *sql.Conn
}

func NewDailySyncStore(ctx context.Context, db *sql.DB) (*DailySyncStore, error) {
	conn, err := db.Conn(ctx)
	if err != nil {
		return nil, err
	}
	var locked bool
	if err = conn.QueryRowContext(ctx, `SELECT pg_try_advisory_lock($1)`, dailySyncLockID).Scan(&locked); err != nil {
		conn.Close()
		return nil, err
	}
	if !locked {
		conn.Close()
		return nil, fmt.Errorf("another market sync is running")
	}
	s := &DailySyncStore{lock: conn}
	if err = EnsureSchema(ctx, db); err != nil {
		s.Close()
		return nil, err
	}
	_, err = db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS market_sync_request_budget (budget_date DATE PRIMARY KEY, calls INTEGER NOT NULL);
 CREATE TABLE IF NOT EXISTS market_sync_day (
 dataset TEXT NOT NULL, trade_date DATE NOT NULL, bar_count INTEGER NOT NULL,
 completed_at TIMESTAMPTZ NOT NULL DEFAULT NOW(), PRIMARY KEY(dataset,trade_date))`)
	if err != nil {
		s.Close()
		return nil, err
	}
	return s, nil
}

func (s *DailySyncStore) Close() {
	// Wait for PostgreSQL to release the lock before the next sync starts.
	// Closing the socket alone races server-side session teardown.
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	_, _ = s.lock.ExecContext(ctx, `SELECT pg_advisory_unlock($1)`, dailySyncLockID)
	// Always discard this dedicated session, including on unlock failure.
	_ = s.lock.Raw(func(any) error { return driver.ErrBadConn })
	_ = s.lock.Close()
}

func (s *DailySyncStore) Completed(ctx context.Context, date time.Time) (bool, error) {
	var done bool
	err := s.lock.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM market_sync_day WHERE dataset=$1 AND trade_date=$2)`, dailysync.Version, date).Scan(&done)
	return done, err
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
	_, err = tx.ExecContext(ctx, `INSERT INTO data_version(version,description) VALUES($1,$2) ON CONFLICT(version) DO NOTHING`, dailysync.Version, "Mutable UNADJUSTED Tushare daily dataset; adjustment factors unavailable")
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
		if b == nil || !b.TradeDate.Equal(date) || b.DataVersion != dailysync.Version || b.AdjFactor != 0 {
			return fmt.Errorf("invalid daily batch")
		}
		// Basic accounts do not provide names or lifecycle metadata. Insert a
		// code-only entry without claiming a listing status; retain richer records.
		_, err = tx.ExecContext(ctx, `INSERT INTO security(stock_code,stock_name,market,asset_type,status) VALUES($1,$1,'CN','STOCK','UNKNOWN') ON CONFLICT(stock_code) DO NOTHING`, b.StockCode)
		if err != nil {
			return err
		}
		if _, err = stmt.ExecContext(ctx, b.StockCode, b.TradeDate, string(b.Period), b.Open, b.High, b.Low, b.Close, b.Volume, b.Amount, nil, b.DataVersion); err != nil {
			return err
		}
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO trading_calendar(trade_date,is_open) VALUES($1,true) ON CONFLICT(trade_date) DO UPDATE SET is_open=true`, date)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO market_sync_day(dataset,trade_date,bar_count) VALUES($1,$2,$3)
 ON CONFLICT(dataset,trade_date) DO UPDATE SET bar_count=EXCLUDED.bar_count,completed_at=NOW()`, dailysync.Version, date, len(bars))
	if err != nil {
		return err
	}
	return tx.Commit()
}

// ReserveRequest persists the Shanghai calendar-day request count across process
// restarts. A failed HTTP call also consumes quota conservatively.
func (s *DailySyncStore) ReserveRequest(ctx context.Context, limit int) error {
	var count int
	err := s.lock.QueryRowContext(ctx, `INSERT INTO market_sync_request_budget(budget_date,calls) VALUES((NOW() AT TIME ZONE 'Asia/Shanghai')::date,1)
 ON CONFLICT(budget_date) DO UPDATE SET calls=market_sync_request_budget.calls+1
 WHERE market_sync_request_budget.calls<$1 RETURNING calls`, limit).Scan(&count)
	if err == sql.ErrNoRows {
		return fmt.Errorf("daily request budget exhausted (%d); resume tomorrow", limit)
	}
	return err
}
