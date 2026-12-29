package postgres

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	domainErr "github.com/agoXQ/QuantLab/app/market/domain/errors"
	"github.com/agoXQ/QuantLab/app/market/domain/security"
	"github.com/agoXQ/QuantLab/app/market/domain/valueobject"
)

// SecurityRepository persists Security aggregates in PostgreSQL.
type SecurityRepository struct {
	db *sql.DB
}

// NewSecurityRepository creates a new SecurityRepository.
func NewSecurityRepository(db *sql.DB) *SecurityRepository {
	return &SecurityRepository{db: db}
}

// GetByCode implements security.Repository.
func (r *SecurityRepository) GetByCode(ctx context.Context, stockCode string) (*security.Security, error) {
	const q = `
		SELECT id, stock_code, stock_name, market, exchange, asset_type,
		       industry, listing_date, delisting_date, status
		FROM security
		WHERE stock_code = $1
		LIMIT 1`
	row := r.db.QueryRowContext(ctx, q, strings.ToUpper(strings.TrimSpace(stockCode)))
	sec, err := scanSecurity(row)
	if err == sql.ErrNoRows {
		return nil, domainErr.ErrSecurityNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("query security: %w", err)
	}
	return sec, nil
}

// List implements security.Repository.
func (r *SecurityRepository) List(ctx context.Context, q security.ListQuery) ([]*security.Security, string, error) {
	limit := q.Limit
	if limit <= 0 {
		limit = 50
	}
	cursorID, err := decodeCursor(q.Cursor)
	if err != nil {
		return nil, "", fmt.Errorf("decode cursor: %w", err)
	}

	conditions, args := securityFilters(q, cursorID)
	out, err := securityRows(ctx, r.db, conditions, args, limit+1, 0)
	if err != nil {
		return nil, "", err
	}
	next := ""
	if len(out) > limit {
		next = encodeCursor(out[limit-1].ID)
		out = out[:limit]
	}
	return out, next, nil
}

// Upsert implements security.Repository.
func (r *SecurityRepository) Upsert(ctx context.Context, sec *security.Security) error {
	return r.BulkUpsert(ctx, []*security.Security{sec})
}

// BulkUpsert implements security.Repository.
func (r *SecurityRepository) BulkUpsert(ctx context.Context, list []*security.Security) error {
	if len(list) == 0 {
		return nil
	}
	const stmt = `
		INSERT INTO security (
			stock_code, stock_name, market, exchange, asset_type,
			industry, listing_date, delisting_date, status, updated_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, NOW())
		ON CONFLICT (stock_code) DO UPDATE SET
			stock_name     = EXCLUDED.stock_name,
			market         = EXCLUDED.market,
			exchange       = EXCLUDED.exchange,
			asset_type     = EXCLUDED.asset_type,
			industry       = EXCLUDED.industry,
			listing_date   = EXCLUDED.listing_date,
			delisting_date = EXCLUDED.delisting_date,
			status         = EXCLUDED.status,
			updated_at     = NOW()`

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	for _, sec := range list {
		sec.Normalize()
		_, err := tx.ExecContext(ctx, stmt,
			sec.StockCode, sec.StockName, string(sec.Market), sec.Exchange,
			string(sec.AssetType), sec.Industry,
			nullDate(sec.ListingDate), nullDate(sec.DelistingDate), string(sec.Status),
		)
		if err != nil {
			return fmt.Errorf("upsert security %s: %w", sec.StockCode, err)
		}
	}
	return tx.Commit()
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanSecurity(row rowScanner) (*security.Security, error) {
	var (
		s         security.Security
		market    sql.NullString
		exchange  sql.NullString
		assetType sql.NullString
		industry  sql.NullString
		status    sql.NullString
		listing   sql.NullTime
		delisting sql.NullTime
		stockName sql.NullString
	)
	if err := row.Scan(
		&s.ID, &s.StockCode, &stockName, &market, &exchange, &assetType,
		&industry, &listing, &delisting, &status,
	); err != nil {
		return nil, err
	}
	s.StockName = stockName.String
	s.Market = valueobject.Market(market.String)
	s.Exchange = exchange.String
	s.AssetType = valueobject.AssetType(assetType.String)
	s.Industry = industry.String
	s.Status = valueobject.SecurityStatus(status.String)
	if listing.Valid {
		s.ListingDate = listing.Time
	}
	if delisting.Valid {
		s.DelistingDate = delisting.Time
	}
	return &s, nil
}

func nullDate(t time.Time) any {
	if t.IsZero() {
		return nil
	}
	return t
}

func securityFilters(q security.ListQuery, after int64) ([]string, []any) {
	args := []any{after}
	conditions := []string{"id > $1"}
	if q.Market != "" {
		args = append(args, string(q.Market))
		conditions = append(conditions, fmt.Sprintf("market = $%d", len(args)))
	}
	if q.Exchange != "" {
		args = append(args, strings.ToUpper(q.Exchange))
		conditions = append(conditions, fmt.Sprintf("exchange = $%d", len(args)))
	}
	if q.AssetType != "" {
		args = append(args, string(q.AssetType))
		conditions = append(conditions, fmt.Sprintf("asset_type = $%d", len(args)))
	}
	if q.Industry != "" {
		args = append(args, q.Industry)
		conditions = append(conditions, fmt.Sprintf("industry = $%d", len(args)))
	}
	if q.Status != "" {
		args = append(args, string(q.Status))
		conditions = append(conditions, fmt.Sprintf("status = $%d", len(args)))
	}
	if q.Keyword != "" {
		args = append(args, q.Keyword)
		conditions = append(conditions, fmt.Sprintf(
			"(strpos(lower(stock_code), lower($%[1]d)) > 0 OR strpos(lower(stock_name), lower($%[1]d)) > 0)", len(args),
		))
	}
	return conditions, args
}

type securityReader interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}

func securityRows(ctx context.Context, db securityReader, conditions []string, args []any, limit int, offset int64) ([]*security.Security, error) {
	args = append(args, limit)

	query := fmt.Sprintf(`
		SELECT id, stock_code, stock_name, market, exchange, asset_type,
		       industry, listing_date, delisting_date, status
		FROM security
		WHERE %s
		ORDER BY id ASC
		LIMIT $%d`, strings.Join(conditions, " AND "), len(args))
	if offset > 0 {
		args = append(args, offset)
		query += fmt.Sprintf(" OFFSET $%d", len(args))
	}

	rows, err := db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list securities: %w", err)
	}
	defer rows.Close()

	out := make([]*security.Security, 0, limit)
	for rows.Next() {
		sec, scanErr := scanSecurity(rows)
		if scanErr != nil {
			return nil, fmt.Errorf("scan security: %w", scanErr)
		}
		out = append(out, sec)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	return out, nil
}

// Locate ranks and reads the page in the same snapshot, even during an import.
func (r *SecurityRepository) Locate(ctx context.Context, q security.ListQuery, l security.Locate) (*security.LocatedPage, error) {
	if !l.Valid() {
		return nil, domainErr.ErrInvalidPage
	}
	tx, err := r.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	conditions, args := securityFilters(q, 0)
	rank := fmt.Sprintf(`
 SELECT count(*), COALESCE(max(pos) FILTER (WHERE stock_code = $%d), 0)
 FROM (SELECT stock_code,row_number() OVER (ORDER BY id) AS pos
       FROM security WHERE %s) ranked`, len(args)+1, strings.Join(conditions, " AND "))
	var total, anchor int32
	if err = tx.QueryRowContext(ctx, rank, append(args, l.AnchorCode)...).Scan(&total, &anchor); err != nil {
		return nil, fmt.Errorf("locate security: %w", err)
	}
	page := l.Resolve(anchor, total)
	offset := (page.Page - 1) * l.Size
	page.Items, err = securityRows(ctx, tx, conditions, args, int(l.Size), int64(offset))
	if err != nil {
		return nil, err
	}
	if len(page.Items) != int(min(total-offset, l.Size)) {
		return nil, fmt.Errorf("inconsistent security page length")
	}
	if anchor > offset && anchor <= offset+int32(len(page.Items)) && page.Items[anchor-offset-1].StockCode != l.AnchorCode {
		return nil, fmt.Errorf("inconsistent security anchor")
	}
	return page, tx.Commit()
}

// ListPage reads the count and rows from one snapshot, even during an import.
func (r *SecurityRepository) ListPage(ctx context.Context, q security.ListQuery, page, size int32) ([]*security.Security, int32, error) {
	tx, err := r.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		return nil, 0, err
	}
	defer tx.Rollback()
	conditions, args := securityFilters(q, 0)
	var total int32
	if err := tx.QueryRowContext(ctx, "SELECT count(*) FROM security WHERE "+strings.Join(conditions, " AND "), args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count securities: %w", err)
	}
	offset := int64(page-1) * int64(size)
	var items []*security.Security
	if offset < int64(total) {
		items, err = securityRows(ctx, tx, conditions, args, int(size), offset)
		if err != nil {
			return nil, 0, err
		}
	}
	return items, total, tx.Commit()
}
