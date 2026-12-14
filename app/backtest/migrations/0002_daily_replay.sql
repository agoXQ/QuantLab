ALTER TABLE backtest_job ADD COLUMN IF NOT EXISTS formula_profile VARCHAR(32) NOT NULL DEFAULT 'quantlab_v1';
ALTER TABLE backtest_job ALTER COLUMN formula_profile SET DEFAULT 'tdx_daily_v1';
ALTER TABLE backtest_job ADD COLUMN IF NOT EXISTS daily_snapshot_id TEXT NOT NULL DEFAULT '';
ALTER TABLE backtest_job ADD COLUMN IF NOT EXISTS indicator_revision TEXT NOT NULL DEFAULT '';
ALTER TABLE backtest_job ADD COLUMN IF NOT EXISTS account_snapshot_id TEXT NOT NULL DEFAULT '';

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
