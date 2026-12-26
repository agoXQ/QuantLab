package postgres

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/lib/pq"

	"github.com/agoXQ/QuantLab/app/market/domain/marketbar"
	"github.com/agoXQ/QuantLab/app/market/domain/valueobject"
	"github.com/agoXQ/QuantLab/pkg/replaymetrics"
)

// MarketBarRepository persists MarketBar entities in PostgreSQL/TimescaleDB.
type MarketBarRepository struct {
	db *sql.DB
}

// NewMarketBarRepository creates a new MarketBarRepository.
func NewMarketBarRepository(db *sql.DB) *MarketBarRepository {
	return &MarketBarRepository{db: db}
}

// Range implements marketbar.Repository.
func (r *MarketBarRepository) Range(ctx context.Context, q marketbar.RangeQuery) ([]*marketbar.MarketBar, error) {
	if strings.TrimSpace(q.StockCode) == "" {
		return nil, marketbar.ErrEmptyStockCode
	}
	period := q.Period
	if period == "" {
		period = valueobject.PeriodDay
	}
	limit := q.Limit
	if limit <= 0 {
		limit = 1000
	}

	args := []any{strings.ToUpper(q.StockCode), string(period)}
	conditions := []string{"stock_code = $1", "period = $2"}
	if !q.Range.Start.IsZero() {
		args = append(args, q.Range.Start)
		conditions = append(conditions, fmt.Sprintf("trade_date >= $%d", len(args)))
	}
	if !q.Range.End.IsZero() {
		args = append(args, q.Range.End)
		conditions = append(conditions, fmt.Sprintf("trade_date <= $%d", len(args)))
	}
	if q.DataVersion != "" {
		args = append(args, q.DataVersion)
		conditions = append(conditions, fmt.Sprintf("data_version = $%d", len(args)))
	}
	args = append(args, limit)
	orderDirection := "ASC"
	wrapAscending := false
	if q.Range.Start.IsZero() && !q.Range.End.IsZero() {
		orderDirection = "DESC"
		wrapAscending = true
	}

	baseQuery := fmt.Sprintf(`
		SELECT stock_code, trade_date, period,
		       COALESCE(open_price, 0), COALESCE(high_price, 0),
		       COALESCE(low_price, 0), COALESCE(close_price, 0),
		       COALESCE(volume, 0), COALESCE(amount, 0),
		       COALESCE(adj_factor, 0), COALESCE(data_version, '')
		FROM market_bar
		WHERE %s
		ORDER BY trade_date %s
		LIMIT $%d`, strings.Join(conditions, " AND "), orderDirection, len(args))
	query := baseQuery
	if wrapAscending {
		query = fmt.Sprintf("SELECT * FROM (%s) recent_bars ORDER BY trade_date ASC", baseQuery)
	}

	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("query market_bar: %w", err)
	}
	defer rows.Close()

	out := make([]*marketbar.MarketBar, 0, limit)
	for rows.Next() {
		var (
			b      marketbar.MarketBar
			period string
		)
		if err := rows.Scan(
			&b.StockCode, &b.TradeDate, &period,
			&b.Open, &b.High, &b.Low, &b.Close,
			&b.Volume, &b.Amount, &b.AdjFactor, &b.DataVersion,
		); err != nil {
			return nil, fmt.Errorf("scan market_bar: %w", err)
		}
		b.Period = valueobject.Period(period)
		out = append(out, &b)
	}
	return out, rows.Err()
}

// RangeBatch returns up to Limit bars per stock, ordered by stock_code and trade_date ascending.
func (r *MarketBarRepository) RangeBatch(ctx context.Context, q marketbar.BatchRangeQuery) (map[string][]*marketbar.MarketBar, error) {
	return r.rangeBatch(ctx, q, false)
}

func (r *MarketBarRepository) rangeBatch(ctx context.Context, q marketbar.BatchRangeQuery, daily bool) (map[string][]*marketbar.MarketBar, error) {
	codes := normalizeStockCodes(q.StockCodes)
	out := make(map[string][]*marketbar.MarketBar, len(codes))
	for _, code := range codes {
		out[code] = nil
	}
	if len(codes) == 0 {
		return out, nil
	}
	period := q.Period
	if period == "" {
		period = valueobject.PeriodDay
	}
	limit := q.Limit
	if limit <= 0 {
		limit = 1000
	}

	args := []any{pq.Array(codes), string(period)}
	conditions := []string{"stock_code = ANY($1)", "period = $2"}
	if !q.Range.Start.IsZero() {
		args = append(args, q.Range.Start)
		conditions = append(conditions, fmt.Sprintf("trade_date >= $%d", len(args)))
	}
	if !q.Range.End.IsZero() {
		args = append(args, q.Range.End)
		conditions = append(conditions, fmt.Sprintf("trade_date <= $%d", len(args)))
	}
	if q.DataVersion != "" {
		args = append(args, q.DataVersion)
		conditions = append(conditions, fmt.Sprintf("data_version = $%d", len(args)))
	}
	args = append(args, limit)
	guarded := daily && boundedDailyWindow(q)
	observe := replaymetrics.Enabled(ctx) && (daily || replaymetrics.Disabled(ctx, "daily"))
	query := batchStatement(strings.Join(conditions, " AND "), len(args), guarded, observe)
	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("query market_bar batch: %w", err)
	}
	defer rows.Close()

	var direct, anyRows bool
	for rows.Next() {
		var b marketbar.MarketBar
		var period string
		fields := [...]any{&b.StockCode, &b.TradeDate, &period, &b.Open, &b.High, &b.Low, &b.Close, &b.Volume, &b.Amount, &b.AdjFactor, &b.DataVersion, &direct}
		cols := fields[:len(fields)-1]
		if observe && guarded {
			cols = fields[:]
		}
		if err := rows.Scan(cols...); err != nil {
			return nil, fmt.Errorf("scan market_bar batch: %w", err)
		}
		anyRows = true
		b.Period = valueobject.Period(period)
		out[b.StockCode] = append(out[b.StockCode], &b)
	}
	if observe && rows.Err() == nil {
		switch {
		case !anyRows:
			replaymetrics.Add(ctx, "empty_queries", 1)
		case direct:
			replaymetrics.Add(ctx, "direct_queries", 1)
		default:
			replaymetrics.Add(ctx, "ranked_queries", 1)
		}
	}
	return out, rows.Err()
}

// Latest implements marketbar.Repository.
func (r *MarketBarRepository) Latest(ctx context.Context, stockCode string, period valueobject.Period, cutoff time.Time) (*marketbar.MarketBar, error) {
	const q = `
		SELECT stock_code, trade_date, period,
		       COALESCE(open_price, 0), COALESCE(high_price, 0),
		       COALESCE(low_price, 0), COALESCE(close_price, 0),
		       COALESCE(volume, 0), COALESCE(amount, 0),
		       COALESCE(adj_factor, 0), COALESCE(data_version, '')
		FROM market_bar
		WHERE stock_code = $1 AND period = $2 AND trade_date <= $3
		ORDER BY trade_date DESC
		LIMIT 1`
	if cutoff.IsZero() {
		cutoff = time.Now().UTC()
	}
	row := r.db.QueryRowContext(ctx, q, strings.ToUpper(stockCode), string(period), cutoff)
	var (
		b   marketbar.MarketBar
		per string
	)
	err := row.Scan(
		&b.StockCode, &b.TradeDate, &per,
		&b.Open, &b.High, &b.Low, &b.Close,
		&b.Volume, &b.Amount, &b.AdjFactor, &b.DataVersion,
	)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	b.Period = valueobject.Period(per)
	return &b, nil
}

// BulkUpsert implements marketbar.Repository.
func (r *MarketBarRepository) BulkUpsert(ctx context.Context, bars []*marketbar.MarketBar) error {
	if len(bars) == 0 {
		return nil
	}
	const stmt = `
		INSERT INTO market_bar (
			stock_code, trade_date, period,
			open_price, high_price, low_price, close_price,
			volume, amount, adj_factor, data_version
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
		ON CONFLICT (stock_code, trade_date, period, data_version) DO UPDATE SET
			open_price  = EXCLUDED.open_price,
			high_price  = EXCLUDED.high_price,
			low_price   = EXCLUDED.low_price,
			close_price = EXCLUDED.close_price,
			volume      = EXCLUDED.volume,
			amount      = EXCLUDED.amount,
			adj_factor  = EXCLUDED.adj_factor`

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	for _, b := range bars {
		_, err := tx.ExecContext(ctx, stmt,
			strings.ToUpper(b.StockCode), b.TradeDate, string(b.Period),
			b.Open, b.High, b.Low, b.Close,
			b.Volume, b.Amount, b.AdjFactor, b.DataVersion,
		)
		if err != nil {
			return fmt.Errorf("upsert market_bar %s %s: %w", b.StockCode, b.TradeDate, err)
		}
	}
	return tx.Commit()
}

func normalizeStockCodes(in []string) []string {
	seen := make(map[string]struct{}, len(in))
	out := make([]string, 0, len(in))
	for _, raw := range in {
		code := strings.ToUpper(strings.TrimSpace(raw))
		if code == "" {
			continue
		}
		if _, ok := seen[code]; ok {
			continue
		}
		seen[code] = struct{}{}
		out = append(out, code)
	}
	return out
}
