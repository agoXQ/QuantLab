// Package postgres provides backtest repository implementations backed by
// PostgreSQL.
//
// Schema management is intentionally embedded so the service can self-
// bootstrap during local development. The canonical migration files live
// under app/backtest/migrations and stay the source of truth for any
// production deployment that runs a dedicated migration tool.
package postgres

import (
	"context"
	"database/sql"
	"fmt"
)

const schemaSQL = `
CREATE TABLE IF NOT EXISTS backtest_job (
    id              BIGSERIAL PRIMARY KEY,
    user_id         BIGINT,
    strategy_id     BIGINT,
    version_id      BIGINT,
    name            VARCHAR(255),
    formula         TEXT NOT NULL,
    universe        TEXT[] NOT NULL,
    benchmark       VARCHAR(64),
    data_version    VARCHAR(32),
    initial_capital NUMERIC(20,2) NOT NULL,
    start_date      DATE NOT NULL,
    end_date        DATE NOT NULL,
    status          VARCHAR(32) NOT NULL DEFAULT 'CREATED',
    error_message   TEXT,
    config          JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    started_at      TIMESTAMPTZ,
    finished_at     TIMESTAMPTZ,
    progress        DOUBLE PRECISION NOT NULL DEFAULT 0
);

ALTER TABLE backtest_job ADD COLUMN IF NOT EXISTS formula_profile VARCHAR(32) NOT NULL DEFAULT 'quantlab_v1';
ALTER TABLE backtest_job ALTER COLUMN formula_profile SET DEFAULT 'tdx_daily_v1';
ALTER TABLE backtest_job ADD COLUMN IF NOT EXISTS daily_snapshot_id TEXT NOT NULL DEFAULT '';
ALTER TABLE backtest_job ADD COLUMN IF NOT EXISTS indicator_revision TEXT NOT NULL DEFAULT '';
ALTER TABLE backtest_job ADD COLUMN IF NOT EXISTS account_snapshot_id TEXT NOT NULL DEFAULT '';

ALTER TABLE backtest_job
    ADD COLUMN IF NOT EXISTS progress DOUBLE PRECISION NOT NULL DEFAULT 0;

CREATE INDEX IF NOT EXISTS idx_backtest_job_user
    ON backtest_job (user_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_backtest_job_strategy
    ON backtest_job (strategy_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_backtest_job_status
    ON backtest_job (status);
CREATE INDEX IF NOT EXISTS idx_backtest_job_started_at
    ON backtest_job (started_at) WHERE started_at IS NOT NULL;

CREATE TABLE IF NOT EXISTS backtest_replay_archive (
    source_job_id BIGINT PRIMARY KEY REFERENCES backtest_job(id),
    archive JSONB NOT NULL,
    fingerprint TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS backtest_replay_migration (
    source_job_id BIGINT PRIMARY KEY REFERENCES backtest_job(id),
    target_job_id BIGINT UNIQUE REFERENCES backtest_job(id),
    reason TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS backtest_preflight(
 id uuid PRIMARY KEY,owner_id bigint NOT NULL,client_id text NOT NULL,grant_id uuid NOT NULL,digest text NOT NULL,
 body bytea,created_at timestamptz NOT NULL DEFAULT now(),expires_at timestamptz NOT NULL,command_id uuid UNIQUE
);
CREATE TABLE IF NOT EXISTS backtest_command_receipt(
 command_id uuid PRIMARY KEY,owner_id bigint NOT NULL,fingerprint bytea NOT NULL,
 job_id bigint NOT NULL,job_status text NOT NULL,reason text NOT NULL,action text NOT NULL,
 created_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE IF NOT EXISTS backtest_dispatch(
 job_id bigint PRIMARY KEY REFERENCES backtest_job ON DELETE CASCADE, due timestamptz DEFAULT now(),
 generation bigint NOT NULL DEFAULT 0, lease_until timestamptz, input_digest text NOT NULL, coverage text NOT NULL,
 created_at timestamptz NOT NULL DEFAULT now()
);
ALTER TABLE backtest_dispatch ADD COLUMN IF NOT EXISTS engine_version text;
CREATE TABLE IF NOT EXISTS backtest_evidence_access (
 owner_id bigint PRIMARY KEY, kinds text[] NOT NULL, expires_at timestamptz NOT NULL
);
CREATE INDEX IF NOT EXISTS dispatch_due ON backtest_dispatch(due) WHERE due IS NOT NULL;
CREATE TABLE IF NOT EXISTS backtest_order (
    id              BIGSERIAL PRIMARY KEY,
    job_id          BIGINT NOT NULL REFERENCES backtest_job(id) ON DELETE CASCADE,
    stock_code      VARCHAR(32) NOT NULL,
    side            VARCHAR(8) NOT NULL,
    quantity        BIGINT NOT NULL,
    limit_price     NUMERIC(20,4),
    status          VARCHAR(16) NOT NULL,
    reason          VARCHAR(64),
    submitted_at    TIMESTAMPTZ NOT NULL,
    filled_at       TIMESTAMPTZ,
    filled_price    NUMERIC(20,4),
    filled_qty      BIGINT
);

CREATE INDEX IF NOT EXISTS idx_backtest_order_job
    ON backtest_order (job_id, submitted_at);

CREATE TABLE IF NOT EXISTS backtest_trade (
    id          BIGSERIAL PRIMARY KEY,
    job_id      BIGINT NOT NULL REFERENCES backtest_job(id) ON DELETE CASCADE,
    order_id    BIGINT NOT NULL REFERENCES backtest_order(id),
    stock_code  VARCHAR(32) NOT NULL,
    side        VARCHAR(8) NOT NULL,
    quantity    BIGINT NOT NULL,
    price       NUMERIC(20,4) NOT NULL,
    commission  NUMERIC(20,4) NOT NULL DEFAULT 0,
    stamp_duty  NUMERIC(20,4) NOT NULL DEFAULT 0,
    slippage    NUMERIC(20,4) NOT NULL DEFAULT 0,
    trade_time  TIMESTAMPTZ NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_backtest_trade_job
    ON backtest_trade (job_id, trade_time);

CREATE TABLE IF NOT EXISTS backtest_portfolio_snapshot (
    job_id      BIGINT NOT NULL REFERENCES backtest_job(id) ON DELETE CASCADE,
    trade_date  DATE NOT NULL,
    cash        NUMERIC(20,2) NOT NULL,
    market_value NUMERIC(20,2) NOT NULL,
    total_asset NUMERIC(20,2) NOT NULL,
    positions   JSONB NOT NULL DEFAULT '[]'::jsonb,
    PRIMARY KEY (job_id, trade_date)
);

CREATE TABLE IF NOT EXISTS backtest_report (
    job_id          BIGINT PRIMARY KEY REFERENCES backtest_job(id) ON DELETE CASCADE,
    start_date      DATE NOT NULL,
    end_date        DATE NOT NULL,
    initial_capital NUMERIC(20,2) NOT NULL,
    final_asset     NUMERIC(20,2) NOT NULL,
    total_return    NUMERIC(10,6) NOT NULL,
    annual_return   NUMERIC(10,6) NOT NULL,
    volatility      NUMERIC(10,6) NOT NULL,
    sharpe_ratio    NUMERIC(10,6) NOT NULL,
    max_drawdown    NUMERIC(10,6) NOT NULL,
    win_rate        NUMERIC(10,6) NOT NULL,
    trade_count     INT NOT NULL DEFAULT 0,
    equity_curve    JSONB NOT NULL DEFAULT '[]'::jsonb,
    generated_at    TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS backtest_explain_log (
    job_id            BIGINT NOT NULL REFERENCES backtest_job(id) ON DELETE CASCADE,
    trade_date        DATE NOT NULL,
    universe_size     INT NOT NULL DEFAULT 0,
    evaluated         BOOLEAN NOT NULL DEFAULT FALSE,
    execution_mode    VARCHAR(32) NOT NULL,
    rebalance_reason  VARCHAR(64),
    buy_signals       JSONB NOT NULL DEFAULT '[]'::jsonb,
    sell_signals      JSONB NOT NULL DEFAULT '[]'::jsonb,
    ranking_signals   JSONB NOT NULL DEFAULT '[]'::jsonb,
    submitted_orders  JSONB NOT NULL DEFAULT '[]'::jsonb,
    matched_orders    JSONB NOT NULL DEFAULT '[]'::jsonb,
    trades            JSONB NOT NULL DEFAULT '[]'::jsonb,
    cash              NUMERIC(20,2) NOT NULL DEFAULT 0,
    market_value      NUMERIC(20,2) NOT NULL DEFAULT 0,
    total_asset       NUMERIC(20,2) NOT NULL DEFAULT 0,
    position_count    INT NOT NULL DEFAULT 0,
    PRIMARY KEY (job_id, trade_date)
);

CREATE INDEX IF NOT EXISTS idx_backtest_explain_log_job_date
    ON backtest_explain_log (job_id, trade_date);
`

// EnsureSchema creates the backtest schema if missing. It is safe to call
// repeatedly; every statement uses IF NOT EXISTS guards so the operation is
// idempotent across boots.
func EnsureSchema(ctx context.Context, db *sql.DB) error {
	if _, err := db.ExecContext(ctx, schemaSQL); err != nil {
		return fmt.Errorf("apply backtest schema: %w", err)
	}
	return nil
}
