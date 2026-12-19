-- Run on the backtest store in the cutover window, after enabling the outbox.
-- Seal the reviewed rows with the change record. Never export user content.
BEGIN TRANSACTION ISOLATION LEVEL REPEATABLE READ READ ONLY;
SELECT c.command_id,c.owner_id,c.job_id,d.generation,j.status,transaction_timestamp() AS observed_at
FROM backtest_command_receipt c JOIN backtest_dispatch d USING(job_id)
JOIN backtest_job j ON j.id=c.job_id AND j.user_id=c.owner_id
WHERE c.action='backtest_run' AND c.reason='' AND j.status IN ('CREATED','QUEUED','RUNNING')
ORDER BY c.command_id;
COMMIT;
-- Separately on MCP, only for a reviewed tuple from that sealed manifest, with
-- new admission paused and unresolved command receipts drained. A false
-- result means stop and investigate. Never feed completed history here.
-- SELECT mcp.manage_inflight(:command_id, :owner_id, :job_id);
