\connect quantlab_backtest
BEGIN ISOLATION LEVEL REPEATABLE READ READ ONLY;
SET LOCAL statement_timeout='10s'; SET LOCAL lock_timeout='1s';
SELECT current_database(),now(),current_setting('transaction_read_only');
SELECT count(*) AS total,count(*) FILTER(WHERE trim(coalesce(data_version,''))='' AND trim(coalesce(daily_snapshot_id,''))='' AND trim(coalesce(account_snapshot_id,''))='' AND trim(coalesce(indicator_revision,''))='') all_four_absent,count(*) FILTER(WHERE EXISTS(SELECT FROM backtest_order o WHERE o.job_id=j.id)) has_orders, count(*) FILTER(WHERE started_at IS NOT NULL) started,count(*) FILTER(WHERE finished_at IS NOT NULL) ended FROM backtest_job j;
SELECT CASE WHEN error_message ~* 'invalid formula|compile|语法|invalid expression|解析失败' THEN 'invalid_or_compile' WHEN error_message ~* 'unsupported|不支持|不可用|下架' THEN 'unsupported' WHEN error_message ~* 'missing|未找到|not found|缺失|no data' THEN 'missing' WHEN error_message ~* 'data port|dataport|provider|not configured' THEN 'provider' ELSE 'unclassified' END AS diagnostic,count(*) FROM backtest_job WHERE status='FAILED' GROUP BY 1;
ROLLBACK;
\connect quantlab_strategy
BEGIN ISOLATION LEVEL REPEATABLE READ READ ONLY;
SET LOCAL statement_timeout='10s'; SET LOCAL lock_timeout='1s';
SELECT current_database(),now(),current_setting('transaction_read_only');
SELECT status,visibility,count(*) AS strategies FROM strategy GROUP BY 1,2 ORDER BY 1,2;
ROLLBACK;
