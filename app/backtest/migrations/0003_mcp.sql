-- Keep the operator upgrade and application bootstrap in sync.
ALTER TABLE backtest_job ADD COLUMN IF NOT EXISTS progress DOUBLE PRECISION NOT NULL DEFAULT 0;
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

-- Signed detail cursors order by local trading day and immutable row id.
CREATE INDEX IF NOT EXISTS idx_order_evidence ON backtest_order
    (job_id, ((submitted_at AT TIME ZONE 'Asia/Shanghai')::date), id);
CREATE INDEX IF NOT EXISTS idx_trade_evidence ON backtest_trade
    (job_id, ((trade_time AT TIME ZONE 'Asia/Shanghai')::date), id);

CREATE INDEX IF NOT EXISTS idx_backtest_job_started_at
    ON backtest_job (started_at) WHERE started_at IS NOT NULL;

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
