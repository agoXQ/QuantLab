\connect quantlab_formula
BEGIN ISOLATION LEVEL REPEATABLE READ READ ONLY;
SET LOCAL statement_timeout='10s'; SET LOCAL lock_timeout='1s';
SELECT current_database(),now(),current_setting('transaction_read_only');
SELECT formula_profile,visibility,count(*) AS formulas,count(*) FILTER(WHERE trim(expression)='') blank FROM saved_formula GROUP BY 1,2 ORDER BY 1,2;
SELECT count(*) AS revisions,count(distinct formula_id) AS represented FROM saved_formula_revision;
SELECT count(*) AS missing_revision FROM saved_formula f WHERE NOT EXISTS (SELECT FROM saved_formula_revision r WHERE r.formula_id=f.id);
ROLLBACK;
\connect quantlab_strategy
BEGIN ISOLATION LEVEL REPEATABLE READ READ ONLY;
SET LOCAL statement_timeout='10s'; SET LOCAL lock_timeout='1s';
SELECT current_database(),now(),current_setting('transaction_read_only');
SELECT count(*) strategies,count(current_version_id) current_version_set,count(*) FILTER(WHERE NOT EXISTS (SELECT FROM strategy_version v WHERE v.strategy_id=s.id)) without_versions FROM strategy s;
SELECT v.formula_profile,count(*) versions,count(distinct v.strategy_id) strategies,count(*) FILTER(WHERE s.current_version_id=v.id) current_versions,count(*) FILTER(WHERE trim(v.formula_text)='') blank,count(*) FILTER(WHERE s.id IS NULL) orphan FROM strategy_version v LEFT JOIN strategy s ON s.id=v.strategy_id GROUP BY 1;
ROLLBACK;
\connect quantlab_backtest
BEGIN ISOLATION LEVEL REPEATABLE READ READ ONLY;
SET LOCAL statement_timeout='10s'; SET LOCAL lock_timeout='1s';
SELECT current_database(),now(),current_setting('transaction_read_only');
SELECT to_regclass('backtest_replay_archive') archive,to_regclass('backtest_replay_migration') migration;
SELECT formula_profile,status,count(*) jobs,count(*) FILTER(WHERE coalesce(user_id,0)<=0) missing_owner,count(*) FILTER(WHERE coalesce(cardinality(universe),0)=0 OR trim(formula)='' OR initial_capital<=0 OR start_date>end_date) invalid_input,count(nullif(data_version,'')) data_version,count(nullif(daily_snapshot_id,'')) daily,count(nullif(account_snapshot_id,'')) account,count(nullif(indicator_revision,'')) indicator,count(*) FILTER(WHERE config='{}') empty_config FROM backtest_job GROUP BY 1,2 ORDER BY 1,2;
SELECT string_agg(table_name,',') AS evidence_tables FROM information_schema.tables WHERE table_schema='public' AND table_name LIKE 'backtest%';
ROLLBACK;
