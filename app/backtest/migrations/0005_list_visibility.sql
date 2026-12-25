ALTER TABLE backtest_job ADD COLUMN IF NOT EXISTS list_hidden_at TIMESTAMPTZ;
CREATE INDEX IF NOT EXISTS idx_backtest_visible_user_id ON backtest_job(user_id,id DESC) WHERE list_hidden_at IS NULL;
