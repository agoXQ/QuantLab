\connect quantlab_formula
BEGIN READ ONLY;
SET LOCAL statement_timeout='8s'; SET LOCAL lock_timeout='1s';
SELECT json_build_array('formula',expression) FROM saved_formula WHERE formula_profile IN ('','quantlab_v1');
ROLLBACK;
\connect quantlab_strategy
BEGIN READ ONLY;
SET LOCAL statement_timeout='8s'; SET LOCAL lock_timeout='1s';
SELECT json_build_array('version',formula_text,buy_rule,sell_rule,risk_rule,position_rule,rebalance_rule,ranking_rule) FROM strategy_version WHERE formula_profile IN ('','quantlab_v1');
ROLLBACK;
\connect quantlab_backtest
BEGIN READ ONLY;
SET LOCAL statement_timeout='8s'; SET LOCAL lock_timeout='1s';
SELECT json_build_array('job',formula,config->>'buy_rule',config->>'sell_rule',config->>'risk_rule',config->>'position_rule',config->>'rebalance_rule',config->>'ranking_rule') FROM backtest_job WHERE formula_profile IN ('','quantlab_v1');
ROLLBACK;
