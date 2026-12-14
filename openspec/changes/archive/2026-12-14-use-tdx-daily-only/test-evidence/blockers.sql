\connect quantlab_backtest
BEGIN ISOLATION LEVEL REPEATABLE READ READ ONLY;
SET LOCAL statement_timeout='10s'; SET LOCAL lock_timeout='1s';
SELECT current_database(),now(),current_setting('transaction_read_only');
SELECT CASE WHEN error_message IS NULL OR error_message='' THEN 'unspecified' WHEN error_message ~* 'timeout|deadline' THEN 'timeout' WHEN error_message ~* 'interrupted|restart' THEN 'restart' WHEN error_message ~* 'cancel' THEN 'cancel' WHEN error_message ~* 'market|bar|trading day|行情|日历' THEN 'market' WHEN error_message ~* 'formula|evaluator|公式|指标' THEN 'formula' WHEN error_message ~* 'queue' THEN 'queue' WHEN error_message ~* 'sql|pq:|database' THEN 'database' ELSE 'other' END AS failure,count(*) FROM backtest_job GROUP BY 1;
SELECT count(*) AS legacy_not_cancelled, count(*) FILTER(WHERE status='COMPLETED') completed,count(*) FILTER(WHERE status IN ('CREATED','QUEUED','RUNNING')) pending,count(*) FILTER(WHERE NOT EXISTS(SELECT FROM backtest_report r WHERE r.job_id=j.id)) no_report,count(*) FILTER(WHERE EXISTS(SELECT FROM backtest_trade t WHERE t.job_id=j.id)) with_trades,count(*) FILTER(WHERE EXISTS(SELECT FROM backtest_portfolio_snapshot p WHERE p.job_id=j.id)) with_positions,count(*) FILTER(WHERE EXISTS(SELECT FROM backtest_explain_log e WHERE e.job_id=j.id)) with_explain,count(*) FILTER(WHERE config ?| array['bars','calendar','adjustment','archive','snapshot']) proof_hints FROM backtest_job j WHERE formula_profile IN ('','quantlab_v1') AND status<>'CANCELLED';
ROLLBACK;
\connect quantlab_market_data
BEGIN ISOLATION LEVEL REPEATABLE READ READ ONLY;
SET LOCAL statement_timeout='10s'; SET LOCAL lock_timeout='1s';
SELECT current_database(),now(),current_setting('transaction_read_only');
SELECT table_schema,table_name FROM information_schema.tables WHERE table_schema IN ('public','market_ingest') AND table_name ~ '(archive|snapshot|calendar|version|replay|market_bar|daily_revision)' ORDER BY 1,2;
ROLLBACK;
