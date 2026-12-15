package postgres

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"

	"github.com/agoXQ/QuantLab/app/backtest/domain/explain"
)

type ExplainRepository struct {
	db *sql.DB
}

func NewExplainRepository(db *sql.DB) *ExplainRepository {
	return &ExplainRepository{db: db}
}

func (r *ExplainRepository) BulkInsert(ctx context.Context, logs []explain.DailyLog) error {
	if len(logs) == 0 {
		return nil
	}
	const stmt = `
		INSERT INTO backtest_explain_log (
			job_id, trade_date, universe_size, evaluated, execution_mode, rebalance_reason,
			buy_signals, sell_signals, ranking_signals, submitted_orders, matched_orders, trades,
			cash, market_value, total_asset, position_count
		) VALUES (
			$1, $2, $3, $4, $5, $6,
			$7, $8, $9, $10, $11, $12,
			$13, $14, $15, $16
		)
		ON CONFLICT (job_id, trade_date) DO UPDATE SET
			universe_size = EXCLUDED.universe_size,
			evaluated = EXCLUDED.evaluated,
			execution_mode = EXCLUDED.execution_mode,
			rebalance_reason = EXCLUDED.rebalance_reason,
			buy_signals = EXCLUDED.buy_signals,
			sell_signals = EXCLUDED.sell_signals,
			ranking_signals = EXCLUDED.ranking_signals,
			submitted_orders = EXCLUDED.submitted_orders,
			matched_orders = EXCLUDED.matched_orders,
			trades = EXCLUDED.trades,
			cash = EXCLUDED.cash,
			market_value = EXCLUDED.market_value,
			total_asset = EXCLUDED.total_asset,
			position_count = EXCLUDED.position_count`
	for _, log := range logs {
		buySignals, err := json.Marshal(log.BuySignals)
		if err != nil {
			return fmt.Errorf("marshal buy signals: %w", err)
		}
		sellSignals, err := json.Marshal(log.SellSignals)
		if err != nil {
			return fmt.Errorf("marshal sell signals: %w", err)
		}
		rankingSignals, err := json.Marshal(log.RankingSignals)
		if err != nil {
			return fmt.Errorf("marshal ranking signals: %w", err)
		}
		submittedOrders, err := json.Marshal(log.SubmittedOrders)
		if err != nil {
			return fmt.Errorf("marshal submitted orders: %w", err)
		}
		matchedOrders, err := json.Marshal(log.MatchedOrders)
		if err != nil {
			return fmt.Errorf("marshal matched orders: %w", err)
		}
		trades, err := json.Marshal(log.Trades)
		if err != nil {
			return fmt.Errorf("marshal trades: %w", err)
		}
		if _, err := output(ctx, r.db).ExecContext(ctx, stmt,
			log.JobID, log.TradeDate, log.UniverseSize, log.Evaluated, log.ExecutionMode, nullableString(log.RebalanceReason),
			buySignals, sellSignals, rankingSignals, submittedOrders, matchedOrders, trades,
			log.PortfolioSnapshot.Cash, log.PortfolioSnapshot.MarketValue, log.PortfolioSnapshot.TotalAsset, log.PortfolioSnapshot.PositionCount,
		); err != nil {
			return fmt.Errorf("upsert backtest_explain_log: %w", err)
		}
	}
	return nil
}

func (r *ExplainRepository) ListByJob(ctx context.Context, jobID int64, limit int) ([]explain.DailyLog, error) {
	if limit <= 0 || limit > 1000 {
		limit = 500
	}
	const q = `
		SELECT job_id, trade_date, universe_size, evaluated, execution_mode, COALESCE(rebalance_reason, ''),
		       buy_signals, sell_signals, ranking_signals, submitted_orders, matched_orders, trades,
		       cash, market_value, total_asset, position_count
		FROM backtest_explain_log
		WHERE job_id = $1
		ORDER BY trade_date ASC
		LIMIT $2`
	rows, err := r.db.QueryContext(ctx, q, jobID, limit)
	if err != nil {
		return nil, fmt.Errorf("query backtest_explain_log: %w", err)
	}
	defer rows.Close()
	out := make([]explain.DailyLog, 0)
	for rows.Next() {
		log, err := scanExplainLog(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, log)
	}
	return out, rows.Err()
}

func scanExplainLog(row scannable) (explain.DailyLog, error) {
	var (
		log             explain.DailyLog
		buySignals      []byte
		sellSignals     []byte
		rankingSignals  []byte
		submittedOrders []byte
		matchedOrders   []byte
		trades          []byte
	)
	err := row.Scan(
		&log.JobID, &log.TradeDate, &log.UniverseSize, &log.Evaluated, &log.ExecutionMode, &log.RebalanceReason,
		&buySignals, &sellSignals, &rankingSignals, &submittedOrders, &matchedOrders, &trades,
		&log.PortfolioSnapshot.Cash, &log.PortfolioSnapshot.MarketValue, &log.PortfolioSnapshot.TotalAsset, &log.PortfolioSnapshot.PositionCount,
	)
	if err != nil {
		return log, err
	}
	if err := json.Unmarshal(buySignals, &log.BuySignals); err != nil {
		return log, fmt.Errorf("unmarshal buy signals: %w", err)
	}
	if err := json.Unmarshal(sellSignals, &log.SellSignals); err != nil {
		return log, fmt.Errorf("unmarshal sell signals: %w", err)
	}
	if err := json.Unmarshal(rankingSignals, &log.RankingSignals); err != nil {
		return log, fmt.Errorf("unmarshal ranking signals: %w", err)
	}
	if err := json.Unmarshal(submittedOrders, &log.SubmittedOrders); err != nil {
		return log, fmt.Errorf("unmarshal submitted orders: %w", err)
	}
	if err := json.Unmarshal(matchedOrders, &log.MatchedOrders); err != nil {
		return log, fmt.Errorf("unmarshal matched orders: %w", err)
	}
	if err := json.Unmarshal(trades, &log.Trades); err != nil {
		return log, fmt.Errorf("unmarshal trades: %w", err)
	}
	return log, nil
}
