package postgres

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	domainErr "github.com/agoXQ/QuantLab/app/training/domain/errors"
	dom "github.com/agoXQ/QuantLab/app/training/domain/training"
)

type BatchRepository struct{ db *sql.DB }

func NewBatchRepository(db *sql.DB) *BatchRepository { return &BatchRepository{db: db} }

func (r *BatchRepository) Save(ctx context.Context, batch *dom.OpportunityBatch, opportunities []*dom.Opportunity) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin save batch: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if err := insertBatch(ctx, tx, batch); err != nil {
		return err
	}
	for _, opportunity := range opportunities {
		if err := insertOpportunity(ctx, tx, opportunity); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (r *BatchRepository) Get(ctx context.Context, batchID string, userID int64) (*dom.OpportunityBatch, error) {
	const q = `
		SELECT batch_id, user_id, mode, COALESCE(formula_id, ''), market, COALESCE(exchange, ''),
		       selected_date, COALESCE(adjustment_type, ''), bar_count, filter_config, fee_config,
		       order_config, margin_config, status, source_strategy_id, source_version_id, created_at, updated_at
		FROM training_opportunity_batches WHERE batch_id = $1 AND user_id = $2`
	batch, err := scanBatch(r.db.QueryRowContext(ctx, q, batchID, userID))
	if err == sql.ErrNoRows {
		return nil, domainErr.ErrOpportunityNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get opportunity batch: %w", err)
	}
	return batch, nil
}

func (r *BatchRepository) ListOpportunities(ctx context.Context, batchID string, userID int64) ([]*dom.Opportunity, error) {
	rows, err := r.db.QueryContext(ctx, opportunitySelectSQL+` WHERE batch_id = $1 AND user_id = $2 ORDER BY sequence_no ASC`, batchID, userID)
	if err != nil {
		return nil, fmt.Errorf("list training opportunities: %w", err)
	}
	defer rows.Close()
	out := make([]*dom.Opportunity, 0)
	for rows.Next() {
		opportunity, err := scanOpportunity(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, opportunity)
	}
	return out, rows.Err()
}

func (r *BatchRepository) GetOpportunity(ctx context.Context, opportunityID string, userID int64) (*dom.Opportunity, error) {
	opportunity, err := scanOpportunity(r.db.QueryRowContext(ctx, opportunitySelectSQL+` WHERE opportunity_id = $1 AND user_id = $2`, opportunityID, userID))
	if err == sql.ErrNoRows {
		return nil, domainErr.ErrOpportunityNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get training opportunity: %w", err)
	}
	return opportunity, nil
}

func (r *BatchRepository) UpdateOpportunity(ctx context.Context, opportunity *dom.Opportunity) error {
	const stmt = `
		UPDATE training_opportunities
		SET status = $1, session_id = NULLIF($2, ''), updated_at = $3
		WHERE opportunity_id = $4 AND user_id = $5`
	res, err := r.db.ExecContext(ctx, stmt, string(opportunity.Status), opportunity.SessionID, opportunity.UpdatedAt, opportunity.OpportunityID, opportunity.UserID)
	if err != nil {
		return fmt.Errorf("update training opportunity: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return domainErr.ErrOpportunityNotFound
	}
	return nil
}

func (r *BatchRepository) UnlockNext(ctx context.Context, batchID string, completedSequence int, userID int64) error {
	const stmt = `
		UPDATE training_opportunities
		SET status = $1, updated_at = now()
		WHERE batch_id = $2 AND user_id = $3 AND sequence_no = $4 AND status = $5`
	_, err := r.db.ExecContext(ctx, stmt, string(dom.OpportunityUnlocked), batchID, userID, completedSequence+1, string(dom.OpportunityLocked))
	if err != nil {
		return fmt.Errorf("unlock next opportunity: %w", err)
	}
	return nil
}

func insertBatch(ctx context.Context, tx *sql.Tx, batch *dom.OpportunityBatch) error {
	const stmt = `
		INSERT INTO training_opportunity_batches (
			batch_id, user_id, mode, formula_id, market, exchange, selected_date, adjustment_type,
			bar_count, filter_config, fee_config, order_config, margin_config, status, source_strategy_id, source_version_id, created_at, updated_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18)`
	_, err := tx.ExecContext(ctx, stmt,
		batch.BatchID, batch.UserID, string(batch.Mode), nullableString(batch.FormulaID), batch.Market, nullableString(batch.Exchange), nullableDate(batch.SelectedDate), nullableString(batch.AdjustmentType),
		batch.BarCount, mustJSON(batch.FilterConfig), mustJSON(batch.FeeConfig), mustJSON(batch.OrderConfig), mustJSON(batch.MarginConfig), batch.Status, batch.SourceStrategyID, batch.SourceVersionID, batch.CreatedAt, batch.UpdatedAt,
	)
	if err != nil {
		return fmt.Errorf("insert opportunity batch: %w", err)
	}
	return nil
}

func insertOpportunity(ctx context.Context, tx *sql.Tx, opportunity *dom.Opportunity) error {
	const stmt = `
		INSERT INTO training_opportunities (
			opportunity_id, batch_id, user_id, symbol, security_name, exchange, market,
			start_trade_date, end_trade_date, preload_start_date, bar_count, sequence_no,
			blind_mode, status, session_id, created_at, updated_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,NULLIF($15, ''),$16,$17)`
	start, err := sqlDate(opportunity.StartTradeDate)
	if err != nil {
		return err
	}
	end, err := sqlDate(opportunity.EndTradeDate)
	if err != nil {
		return err
	}
	preload, err := sqlDate(opportunity.PreloadDate)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, stmt,
		opportunity.OpportunityID, opportunity.BatchID, opportunity.UserID, opportunity.Symbol, opportunity.SecurityName, opportunity.Exchange, opportunity.Market,
		start, end, preload, opportunity.BarCount, opportunity.SequenceNo, opportunity.BlindMode, string(opportunity.Status), opportunity.SessionID, opportunity.CreatedAt, opportunity.UpdatedAt,
	)
	if err != nil {
		return fmt.Errorf("insert training opportunity: %w", err)
	}
	return nil
}

func scanBatch(row interface{ Scan(dest ...any) error }) (*dom.OpportunityBatch, error) {
	var b dom.OpportunityBatch
	var mode string
	var selected sql.NullTime
	var filterJSON, feeJSON, orderJSON, marginJSON []byte
	if err := row.Scan(&b.BatchID, &b.UserID, &mode, &b.FormulaID, &b.Market, &b.Exchange, &selected, &b.AdjustmentType, &b.BarCount, &filterJSON, &feeJSON, &orderJSON, &marginJSON, &b.Status, &b.SourceStrategyID, &b.SourceVersionID, &b.CreatedAt, &b.UpdatedAt); err != nil {
		return nil, err
	}
	b.Mode = dom.Mode(mode)
	_ = json.Unmarshal(filterJSON, &b.FilterConfig)
	_ = json.Unmarshal(feeJSON, &b.FeeConfig)
	_ = json.Unmarshal(orderJSON, &b.OrderConfig)
	_ = json.Unmarshal(marginJSON, &b.MarginConfig)
	if selected.Valid {
		b.SelectedDate = formatDate(selected.Time)
	}
	return &b, nil
}

const opportunitySelectSQL = `
	SELECT opportunity_id, batch_id, user_id, symbol, security_name, exchange, market,
	       start_trade_date, end_trade_date, preload_start_date, bar_count, sequence_no,
	       blind_mode, status, COALESCE(session_id, ''), created_at, updated_at
	FROM training_opportunities`

func scanOpportunity(row interface{ Scan(dest ...any) error }) (*dom.Opportunity, error) {
	var o dom.Opportunity
	var start, end, preload time.Time
	var status string
	if err := row.Scan(&o.OpportunityID, &o.BatchID, &o.UserID, &o.Symbol, &o.SecurityName, &o.Exchange, &o.Market, &start, &end, &preload, &o.BarCount, &o.SequenceNo, &o.BlindMode, &status, &o.SessionID, &o.CreatedAt, &o.UpdatedAt); err != nil {
		return nil, err
	}
	o.StartTradeDate = formatDate(start)
	o.EndTradeDate = formatDate(end)
	o.PreloadDate = formatDate(preload)
	o.Status = dom.OpportunityStatus(status)
	return &o, nil
}
