-- 0 legacy, 1 sealed but never eligible for acceptance, 2 acknowledged by MCP.
ALTER TABLE backtest_preflight ADD COLUMN IF NOT EXISTS delivery smallint NOT NULL DEFAULT 0
    CHECK (delivery IN (0,1,2));
CREATE INDEX IF NOT EXISTS backtest_preflight_unclaimed ON backtest_preflight(expires_at)
    WHERE delivery=1 AND command_id IS NULL AND body IS NOT NULL;
CREATE INDEX IF NOT EXISTS backtest_receipt_created_job ON backtest_command_receipt(job_id, owner_id)
    WHERE action='backtest_run' AND reason='';
