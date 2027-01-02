BEGIN;
SET LOCAL lock_timeout = '5s';
SET LOCAL search_path = public;
ALTER TABLE security ADD COLUMN IF NOT EXISTS backtest_excluded boolean NOT NULL DEFAULT false;
CREATE TABLE IF NOT EXISTS backtest_exclusion_seed (
    batch text PRIMARY KEY,
    digest text NOT NULL,
    applied_at timestamptz NOT NULL DEFAULT now()
);
COMMIT;
