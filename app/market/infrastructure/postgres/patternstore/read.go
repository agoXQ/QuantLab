// Package patternstore reads a single consistent batch without triggering ingestion.
package patternstore

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/agoXQ/QuantLab/app/market/domain/marketbar"
	"github.com/lib/pq"
)

type Snapshot struct {
	Cache               *WindowCache
	days                []publication
	Tx                  *sql.Tx
	Version             string
	Date                string
	Sample              bool
	FactorSource, Batch string
	Covered, Total      int
}
type Stock struct {
	symbol     string
	Quotes     []Quote
	Code, Name string
	Bars       []*marketbar.MarketBar
}

var ErrMissing = errors.New("日线或复权因子批次尚未就绪")

func (s *Snapshot) Ready(ctx context.Context) error {
	if s.Sample {
		return s.Tx.QueryRowContext(ctx, "SELECT trade_date::text FROM market_bar WHERE data_version=$1 AND period='day' ORDER BY trade_date DESC LIMIT 1", s.Version).Scan(&s.Date)
	}
	switch s.FactorSource {
	case "daoshare":
		return s.prepareDao(ctx)
	case "baostock":
		err := s.Tx.QueryRowContext(ctx, `WITH d AS (
    SELECT trade_date,bar_count FROM market_sync_day WHERE dataset=$1 ORDER BY trade_date DESC LIMIT 1)
    SELECT d.trade_date::text,b.snapshot,b.covered,b.total FROM d
    JOIN pattern_batch b ON b.dataset=$1 AND b.trade_date=d.trade_date
    JOIN pattern_current c USING(dataset,snapshot)
    WHERE b.algorithm='baostock-fore-v3' AND b.total=d.bar_count AND b.covered>0
    AND d.bar_count=(SELECT count(*) FROM market_bar WHERE period='day' AND data_version=$1 AND trade_date=d.trade_date)`, s.Version).Scan(&s.Date, &s.Batch, &s.Covered, &s.Total)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrMissing
		}
		return err
	case "", "tushare":
	default:
		return ErrMissing
	}
	var ok bool
	err := s.Tx.QueryRowContext(ctx, `WITH d AS (SELECT trade_date,bar_count FROM market_sync_day WHERE dataset=$1 ORDER BY trade_date DESC LIMIT 1)
 SELECT trade_date::text, bar_count>0 AND bar_count=(SELECT count(*) FROM market_bar WHERE period='day' AND data_version=$1 AND trade_date=d.trade_date)
 AND EXISTS(SELECT 1 FROM market_factor_day WHERE trade_date=d.trade_date) FROM d`, s.Version).Scan(&s.Date, &ok)
	if err != nil {
		return err
	}
	if !ok {
		return ErrMissing
	}
	return nil
}
func (s Snapshot) Watch(ctx context.Context, owner int64) ([]string, error) {
	rows, err := s.Tx.QueryContext(ctx, "SELECT stock_code FROM market_research.watch_stock WHERE owner_id=$1", owner)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var codes []string
	for rows.Next() {
		var code string
		if err := rows.Scan(&code); err != nil {
			return nil, err
		}
		codes = append(codes, code)
	}
	return codes, rows.Err()
}

// A lateral index scan bounds the volume per security, including suspended stocks.
func (s Snapshot) Read(ctx context.Context, end string, limit int, codes []string, exclude string) ([]Stock, error) {
	if !s.Sample && s.FactorSource == "daoshare" {
		return s.readDao(ctx, end, limit, codes, exclude)
	}
	factor, completed, join := "b.adj_factor", "", ""
	if !s.Sample {
		factor = "a.adj_factor"
		completed = " AND EXISTS (SELECT 1 FROM market_sync_day d WHERE d.dataset=$1 AND d.trade_date=m.trade_date)"
		join = ` LEFT JOIN market_adjustment_factor a ON a.stock_code=b.stock_code AND a.trade_date=b.trade_date
 AND EXISTS(SELECT 1 FROM market_factor_day f WHERE f.trade_date=b.trade_date)`
	}
	args := []any{s.Version, end, limit, exclude, pq.Array(codes)}
	if !s.Sample && s.FactorSource == "baostock" {
		if s.Batch == "" {
			return nil, ErrMissing
		}
		args = append(args, s.Batch)
		factor = "CASE WHEN v.reconciled=false OR p.trade_date IS NOT NULL THEN a.factor END"
		join = ` LEFT JOIN pattern_coverage v ON v.snapshot=$6 AND v.stock_code=s.stock_code
          LEFT JOIN pattern_interval a ON a.snapshot=v.snapshot AND a.stock_code=v.stock_code
              AND b.trade_date>=a.starts AND b.trade_date<a.ends
          LEFT JOIN pattern_proof p ON v.reconciled AND p.snapshot=v.snapshot AND p.stock_code=v.stock_code
              AND p.trade_date=b.trade_date AND p.o=b.open_price AND p.h=b.high_price
              AND p.l=b.low_price AND p.c=b.close_price`
	}
	query := `SELECT s.stock_code,coalesce(s.stock_name,''),b.trade_date,
 coalesce(b.open_price,0)::float8,coalesce(b.high_price,0)::float8,coalesce(b.low_price,0)::float8,
 coalesce(b.close_price,0)::float8,coalesce(b.volume,0),coalesce(` + factor + `,0)::float8
 FROM security s LEFT JOIN LATERAL
 (SELECT * FROM market_bar m WHERE m.stock_code=s.stock_code AND m.period='day' AND m.data_version=$1
 AND m.trade_date<=$2::date AND m.volume>0 ` + completed + ` ORDER BY m.trade_date DESC LIMIT $3) b ON true ` + join + `
 WHERE s.market='CN' AND s.asset_type='STOCK' AND s.stock_code<>$4
 AND ($5::text[] IS NULL OR s.stock_code=ANY($5::text[]))
 AND (s.listing_date IS NULL OR s.listing_date<=$2::date)
 AND (s.delisting_date IS NULL OR s.delisting_date>$2::date)
 ORDER BY s.stock_code,b.trade_date`
	rows, err := s.Tx.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var result []Stock
	for rows.Next() {
		var code, name string
		var date sql.NullTime
		var b marketbar.MarketBar
		if err = rows.Scan(&code, &name, &date, &b.Open, &b.High, &b.Low, &b.Close, &b.Volume, &b.AdjFactor); err != nil {
			return nil, err
		}
		if len(result) == 0 || result[len(result)-1].Code != code {
			result = append(result, Stock{Code: code, Name: name, Bars: make([]*marketbar.MarketBar, 0, limit)})
		}
		if date.Valid {
			b.TradeDate = date.Time
			b.StockCode = code
			st := &result[len(result)-1]
			st.Bars = append(st.Bars, &b)
		}
	}
	return result, rows.Err()
}
func Day(t time.Time) string { return t.Format(time.DateOnly) }
