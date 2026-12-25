package postgres

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"

	stratErr "github.com/agoXQ/QuantLab/app/strategy/domain/errors"
	domstrategy "github.com/agoXQ/QuantLab/app/strategy/domain/strategy"
	domversion "github.com/agoXQ/QuantLab/app/strategy/domain/version"
)

// VersionRepository persists StrategyVersion aggregates.
type VersionRepository struct {
	db *sql.DB
}

func NewVersionRepository(db *sql.DB) *VersionRepository {
	return &VersionRepository{db: db}
}

func (r *VersionRepository) Create(ctx context.Context, v *domversion.StrategyVersion) error {
	return insertVersion(ctx, r.db, v)
}

type queryRow interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

func insertVersion(ctx context.Context, db queryRow, v *domversion.StrategyVersion) error {
	if v == nil {
		return stratErr.ErrInvalidVersion
	}
	var plan any
	if v.TradingPlan != nil {
		raw, err := json.Marshal(v.TradingPlan)
		if err != nil {
			return err
		}
		plan = string(raw)
	}
	const stmt = `
		INSERT INTO strategy_version (
			strategy_id, version_no, formula_text,
			buy_rule, sell_rule, risk_rule,
			position_rule, rebalance_rule, ranking_rule, change_log,
			created_by, created_at, formula_profile, trading_plan
		) VALUES (
			$1, $2, $3, $4, $5, $6, $7, $8, $9, $10, NULLIF($11, 0), $12, $13, $14
		) RETURNING id`
	return db.QueryRowContext(ctx, stmt,
		v.StrategyID, v.VersionNo, v.FormulaText,
		nullableString(v.BuyRule), nullableString(v.SellRule), nullableString(v.RiskRule),
		nullableString(v.PositionRule), nullableString(v.RebalanceRule), nullableString(v.RankingRule), nullableString(v.ChangeLog),
		v.CreatedBy, v.CreatedAt, v.FormulaProfile, plan,
	).Scan(&v.ID)
}

func (r *VersionRepository) Get(ctx context.Context, id int64) (*domversion.StrategyVersion, error) {
	const q = `
		SELECT id, strategy_id, version_no, formula_text, COALESCE(NULLIF(formula_profile, ''), 'quantlab_v1'),
		       COALESCE(buy_rule, ''), COALESCE(sell_rule, ''), COALESCE(risk_rule, ''),
		       COALESCE(position_rule, ''), COALESCE(rebalance_rule, ''), COALESCE(ranking_rule, ''), COALESCE(change_log, ''),
		       COALESCE(created_by, 0), created_at, trading_plan
		FROM strategy_version WHERE id = $1`
	row := r.db.QueryRowContext(ctx, q, id)
	v, err := scanVersion(row)
	if err == sql.ErrNoRows {
		return nil, stratErr.ErrVersionNotFound
	}
	return v, err
}

func (r *VersionRepository) ListByStrategy(ctx context.Context, strategyID int64, limit int) ([]*domversion.StrategyVersion, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	const q = `
		SELECT id, strategy_id, version_no, formula_text, COALESCE(NULLIF(formula_profile, ''), 'quantlab_v1'),
		       COALESCE(buy_rule, ''), COALESCE(sell_rule, ''), COALESCE(risk_rule, ''),
		       COALESCE(position_rule, ''), COALESCE(rebalance_rule, ''), COALESCE(ranking_rule, ''), COALESCE(change_log, ''),
		       COALESCE(created_by, 0), created_at, trading_plan
		FROM strategy_version WHERE strategy_id = $1 ORDER BY id DESC LIMIT $2`
	rows, err := r.db.QueryContext(ctx, q, strategyID, limit)
	if err != nil {
		return nil, fmt.Errorf("query strategy_version: %w", err)
	}
	defer rows.Close()
	out := make([]*domversion.StrategyVersion, 0)
	for rows.Next() {
		v, err := scanVersion(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

func (r *VersionRepository) LatestNumber(ctx context.Context, strategyID int64) (int, error) {
	const q = `SELECT COUNT(*) FROM strategy_version WHERE strategy_id = $1`
	var count int
	if err := r.db.QueryRowContext(ctx, q, strategyID).Scan(&count); err != nil {
		return 0, fmt.Errorf("count strategy_version: %w", err)
	}
	return count, nil
}

func scanVersion(row scannable) (*domversion.StrategyVersion, error) {
	var v domversion.StrategyVersion
	var plan []byte
	if err := row.Scan(
		&v.ID, &v.StrategyID, &v.VersionNo, &v.FormulaText, &v.FormulaProfile,
		&v.BuyRule, &v.SellRule, &v.RiskRule,
		&v.PositionRule, &v.RebalanceRule, &v.RankingRule, &v.ChangeLog,
		&v.CreatedBy, &v.CreatedAt, &plan,
	); err != nil {
		return nil, err
	}
	if len(plan) > 0 {
		if err := json.Unmarshal(plan, &v.TradingPlan); err != nil {
			return nil, err
		}
	}
	return &v, nil
}

func (r *VersionRepository) Attach(ctx context.Context, repo domstrategy.Repository, st *domstrategy.Strategy, v *domversion.StrategyVersion) error {
	if sr, ok := repo.(*StrategyRepository); !ok || sr.db != r.db {
		return stratErr.ErrInvalidStrategy
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	prev := st.CurrentVersionID
	status := st.Status
	if err = insertVersion(ctx, tx, v); err != nil {
		return err
	}
	if err = st.AttachVersion(v.ID, v.CreatedAt); err != nil {
		return err
	}
	res, err := tx.ExecContext(ctx, `UPDATE strategy SET current_version_id=$1,status=$2,updated_at=$3 WHERE id=$4 AND COALESCE(current_version_id,0)=$5 AND status=$6 AND deletion_token IS NULL AND status<>'ARCHIVED'`, v.ID, st.Status, st.UpdatedAt, st.ID, prev, status)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return stratErr.ErrInvalidVersion
	}
	return tx.Commit()
}
