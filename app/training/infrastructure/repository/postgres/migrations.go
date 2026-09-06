// Package postgres owns the SQL schema bootstrap for Training Service.
package postgres

import (
	"context"
	"database/sql"
	"fmt"
)

const schemaSQL = `
CREATE TABLE IF NOT EXISTS training_accounts (
    id BIGSERIAL PRIMARY KEY,
    user_id BIGINT NOT NULL UNIQUE,
    cash NUMERIC(20,4) NOT NULL DEFAULT 100000,
    frozen_cash NUMERIC(20,4) NOT NULL DEFAULT 0,
    total_asset NUMERIC(20,4) NOT NULL DEFAULT 100000,
    cumulative_profit NUMERIC(20,4) NOT NULL DEFAULT 0,
    cumulative_return NUMERIC(20,8) NOT NULL DEFAULT 0,
    training_count BIGINT NOT NULL DEFAULT 0,
    win_count BIGINT NOT NULL DEFAULT 0,
    loss_count BIGINT NOT NULL DEFAULT 0,
    bankrupt_count BIGINT NOT NULL DEFAULT 0,
    max_drawdown NUMERIC(20,8) NOT NULL DEFAULT 0,
    total_trade_count BIGINT NOT NULL DEFAULT 0,
    avg_holding_days NUMERIC(20,4) NOT NULL DEFAULT 0,
    profit_loss_ratio NUMERIC(20,8),
    status VARCHAR(32) NOT NULL DEFAULT 'ACTIVE',
    version BIGINT NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS training_opportunity_batches (
    id BIGSERIAL PRIMARY KEY,
    batch_id VARCHAR(64) NOT NULL UNIQUE,
    user_id BIGINT NOT NULL,
    mode VARCHAR(32) NOT NULL,
    formula_id VARCHAR(64),
    market VARCHAR(32) NOT NULL DEFAULT 'CN_A',
    exchange VARCHAR(32),
    selected_date DATE,
    adjustment_type VARCHAR(32),
    bar_count INT NOT NULL,
    filter_config JSONB NOT NULL DEFAULT '{}'::jsonb,
    fee_config JSONB NOT NULL DEFAULT '{}'::jsonb,
    order_config JSONB NOT NULL DEFAULT '{}'::jsonb,
    margin_config JSONB NOT NULL DEFAULT '{}'::jsonb,
    status VARCHAR(32) NOT NULL,
    source_strategy_id BIGINT NOT NULL DEFAULT 0,
    source_version_id BIGINT NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_training_opportunity_batches_user_status
ON training_opportunity_batches (user_id, status);

CREATE TABLE IF NOT EXISTS training_opportunities (
    id BIGSERIAL PRIMARY KEY,
    opportunity_id VARCHAR(64) NOT NULL UNIQUE,
    batch_id VARCHAR(64) NOT NULL,
    user_id BIGINT NOT NULL,
    symbol VARCHAR(32) NOT NULL,
    security_name VARCHAR(128) NOT NULL,
    exchange VARCHAR(32) NOT NULL,
    market VARCHAR(32) NOT NULL,
    start_trade_date DATE NOT NULL,
    end_trade_date DATE NOT NULL,
    preload_start_date DATE NOT NULL,
    bar_count INT NOT NULL,
    sequence_no INT NOT NULL,
    blind_mode BOOLEAN NOT NULL DEFAULT false,
    status VARCHAR(32) NOT NULL,
    session_id VARCHAR(64),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_training_opportunities_batch_seq
ON training_opportunities (batch_id, sequence_no);

CREATE UNIQUE INDEX IF NOT EXISTS uk_training_results_user_symbol_date_guard
ON training_opportunities (user_id, symbol, start_trade_date);

CREATE TABLE IF NOT EXISTS training_sessions (
    id BIGSERIAL PRIMARY KEY,
    session_id VARCHAR(64) NOT NULL UNIQUE,
    opportunity_id VARCHAR(64) NOT NULL UNIQUE,
    user_id BIGINT NOT NULL,
    symbol VARCHAR(32) NOT NULL,
    security_name VARCHAR(128) NOT NULL,
    market VARCHAR(32) NOT NULL,
    exchange VARCHAR(32) NOT NULL,
    mode VARCHAR(32) NOT NULL,
    blind_mode BOOLEAN NOT NULL DEFAULT false,
    status VARCHAR(32) NOT NULL,
    start_trade_date DATE NOT NULL,
    end_trade_date DATE NOT NULL,
    preload_start_date DATE NOT NULL,
    bar_count INT NOT NULL,
    current_bar_index INT NOT NULL DEFAULT 0,
    current_stage VARCHAR(32) NOT NULL DEFAULT 'OPEN_STAGE',
    initial_asset NUMERIC(20,4) NOT NULL,
    initial_cash NUMERIC(20,4) NOT NULL,
    current_cash NUMERIC(20,4) NOT NULL,
    frozen_cash NUMERIC(20,4) NOT NULL DEFAULT 0,
    current_asset NUMERIC(20,4) NOT NULL,
    fee_config JSONB NOT NULL DEFAULT '{}'::jsonb,
    order_config JSONB NOT NULL DEFAULT '{}'::jsonb,
    margin_config JSONB NOT NULL DEFAULT '{}'::jsonb,
    source_strategy_id BIGINT NOT NULL DEFAULT 0,
    source_version_id BIGINT NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    completed_at TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS idx_training_sessions_user_status
ON training_sessions (user_id, status);

CREATE INDEX IF NOT EXISTS idx_training_sessions_blind_user_session
ON training_sessions (blind_mode, user_id, session_id);

CREATE TABLE IF NOT EXISTS training_orders (
    id BIGSERIAL PRIMARY KEY,
    order_id VARCHAR(64) NOT NULL UNIQUE,
    client_order_id VARCHAR(128),
    session_id VARCHAR(64) NOT NULL,
    user_id BIGINT NOT NULL,
    symbol VARCHAR(32) NOT NULL,
    side VARCHAR(16) NOT NULL,
    order_type VARCHAR(32) NOT NULL,
    price NUMERIC(20,4),
    quantity BIGINT NOT NULL,
    hand_count BIGINT NOT NULL,
    stage VARCHAR(32) NOT NULL,
    bar_index INT NOT NULL,
    trade_date DATE NOT NULL,
    time_in_force VARCHAR(16) NOT NULL,
    status VARCHAR(32) NOT NULL,
    frozen_cash NUMERIC(20,4) NOT NULL DEFAULT 0,
    frozen_quantity BIGINT NOT NULL DEFAULT 0,
    reject_reason VARCHAR(512),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    cancelled_at TIMESTAMPTZ,
    filled_at TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS idx_training_orders_session_status
ON training_orders (session_id, status);

CREATE TABLE IF NOT EXISTS training_trades (
    id BIGSERIAL PRIMARY KEY,
    trade_id VARCHAR(64) NOT NULL UNIQUE,
    order_id VARCHAR(64) NOT NULL,
    session_id VARCHAR(64) NOT NULL,
    user_id BIGINT NOT NULL,
    symbol VARCHAR(32) NOT NULL,
    side VARCHAR(16) NOT NULL,
    price NUMERIC(20,4) NOT NULL,
    quantity BIGINT NOT NULL,
    amount NUMERIC(20,4) NOT NULL,
    commission NUMERIC(20,4) NOT NULL DEFAULT 0,
    stamp_tax NUMERIC(20,4) NOT NULL DEFAULT 0,
    transfer_fee NUMERIC(20,4) NOT NULL DEFAULT 0,
    total_fee NUMERIC(20,4) NOT NULL DEFAULT 0,
    stage VARCHAR(32) NOT NULL,
    bar_index INT NOT NULL,
    trade_date DATE NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_training_trades_session
ON training_trades (session_id, bar_index, stage);

CREATE TABLE IF NOT EXISTS training_positions (
    id BIGSERIAL PRIMARY KEY,
    session_id VARCHAR(64) NOT NULL UNIQUE,
    user_id BIGINT NOT NULL,
    symbol VARCHAR(32) NOT NULL,
    total_quantity BIGINT NOT NULL DEFAULT 0,
    available_quantity BIGINT NOT NULL DEFAULT 0,
    frozen_quantity BIGINT NOT NULL DEFAULT 0,
    today_buy_quantity BIGINT NOT NULL DEFAULT 0,
    cost_amount NUMERIC(20,4) NOT NULL DEFAULT 0,
    avg_cost_price NUMERIC(20,4) NOT NULL DEFAULT 0,
    market_value NUMERIC(20,4) NOT NULL DEFAULT 0,
    unrealized_pnl NUMERIC(20,4) NOT NULL DEFAULT 0,
    realized_pnl NUMERIC(20,4) NOT NULL DEFAULT 0,
    last_trade_date DATE,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS training_snapshots (
    id BIGSERIAL PRIMARY KEY,
    snapshot_id VARCHAR(64) NOT NULL UNIQUE,
    session_id VARCHAR(64) NOT NULL,
    user_id BIGINT NOT NULL,
    bar_index INT NOT NULL,
    stage VARCHAR(32) NOT NULL,
    trade_date DATE NOT NULL,
    cash NUMERIC(20,4) NOT NULL,
    frozen_cash NUMERIC(20,4) NOT NULL,
    position_quantity BIGINT NOT NULL,
    available_quantity BIGINT NOT NULL,
    frozen_quantity BIGINT NOT NULL,
    market_value NUMERIC(20,4) NOT NULL,
    total_asset NUMERIC(20,4) NOT NULL,
    drawdown NUMERIC(20,8) NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_training_snapshots_session_cursor
ON training_snapshots (session_id, bar_index, stage);

CREATE TABLE IF NOT EXISTS training_results (
    id BIGSERIAL PRIMARY KEY,
    result_id VARCHAR(64) NOT NULL UNIQUE,
    session_id VARCHAR(64) NOT NULL UNIQUE,
    user_id BIGINT NOT NULL,
    symbol VARCHAR(32) NOT NULL,
    security_name VARCHAR(128) NOT NULL,
    market VARCHAR(32) NOT NULL,
    exchange VARCHAR(32) NOT NULL,
    start_trade_date DATE NOT NULL,
    end_trade_date DATE NOT NULL,
    initial_asset NUMERIC(20,4) NOT NULL,
    final_asset NUMERIC(20,4) NOT NULL,
    profit_amount NUMERIC(20,4) NOT NULL,
    return_rate NUMERIC(20,8) NOT NULL,
    is_win BOOLEAN NOT NULL,
    max_drawdown NUMERIC(20,8) NOT NULL,
    trade_count BIGINT NOT NULL,
    holding_days BIGINT NOT NULL,
    profit_loss_ratio NUMERIC(20,8),
    success_rate NUMERIC(20,8),
    total_fee NUMERIC(20,4) NOT NULL,
    forced_liquidation BOOLEAN NOT NULL DEFAULT false,
    bankrupt_after_completed BOOLEAN NOT NULL DEFAULT false,
    source_strategy_id BIGINT NOT NULL DEFAULT 0,
    source_version_id BIGINT NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    completed_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE UNIQUE INDEX IF NOT EXISTS uk_training_results_user_symbol_date
ON training_results (user_id, symbol, start_trade_date);

CREATE INDEX IF NOT EXISTS idx_training_results_completed_user
ON training_results (completed_at, user_id);

CREATE INDEX IF NOT EXISTS idx_training_results_user_session
ON training_results (user_id, session_id);

CREATE INDEX IF NOT EXISTS idx_training_results_return_rate
ON training_results (return_rate);

ALTER TABLE training_opportunity_batches
ADD COLUMN IF NOT EXISTS source_strategy_id BIGINT NOT NULL DEFAULT 0;
ALTER TABLE training_opportunity_batches
ADD COLUMN IF NOT EXISTS source_version_id BIGINT NOT NULL DEFAULT 0;
ALTER TABLE training_sessions
ADD COLUMN IF NOT EXISTS source_strategy_id BIGINT NOT NULL DEFAULT 0;
ALTER TABLE training_sessions
ADD COLUMN IF NOT EXISTS source_version_id BIGINT NOT NULL DEFAULT 0;
ALTER TABLE training_results
ADD COLUMN IF NOT EXISTS source_strategy_id BIGINT NOT NULL DEFAULT 0;
ALTER TABLE training_results
ADD COLUMN IF NOT EXISTS source_version_id BIGINT NOT NULL DEFAULT 0;


CREATE TABLE IF NOT EXISTS training_replay_bars (
    id BIGSERIAL PRIMARY KEY,
    session_id VARCHAR(64) NOT NULL,
    user_id BIGINT NOT NULL,
    symbol VARCHAR(32) NOT NULL,
    bar_index INT NOT NULL,
    trade_date DATE NOT NULL,
    open NUMERIC(20,4) NOT NULL,
    close NUMERIC(20,4) NOT NULL,
    high NUMERIC(20,4) NOT NULL,
    low NUMERIC(20,4) NOT NULL,
    volume NUMERIC(30,4),
    amount NUMERIC(30,4),
    pct_change NUMERIC(20,8),
    limit_up NUMERIC(20,4),
    limit_down NUMERIC(20,4),
    limit_status VARCHAR(32),
    tradable BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (session_id, bar_index)
);
`

func EnsureSchema(ctx context.Context, db *sql.DB) error {
	if _, err := db.ExecContext(ctx, schemaSQL); err != nil {
		return fmt.Errorf("apply training schema: %w", err)
	}
	return nil
}

func SchemaForTest() string { return schemaSQL }
