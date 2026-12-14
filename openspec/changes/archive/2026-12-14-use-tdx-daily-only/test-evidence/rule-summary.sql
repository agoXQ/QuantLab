\connect quantlab_formula
BEGIN ISOLATION LEVEL REPEATABLE READ READ ONLY;
SET LOCAL statement_timeout='10s'; SET LOCAL lock_timeout='1s';
SELECT current_database(),now(),current_setting('transaction_read_only');
WITH rules AS (SELECT upper(expression) AS r FROM saved_formula WHERE formula_profile IN ('','quantlab_v1'))
SELECT count(*) AS records,
 count(*) FILTER(WHERE r ~ '\m(BACKSET|REFX|REFXV|BARSNEXT|ZIG|ZIGA|PEAK|TROUGH|FILTERX)\M') future_hint,
 count(*) FILTER(WHERE r ~ '\m(ZHBLOCK|ZDBLOCK|ZHBLOCKNUM|ZDBLOCKNUM|TOKENWORD)\M') account_hint,
 count(*) FILTER(WHERE r ~ '\m(HORCALC|INSORT|INSUM|CALCSTOCKINDEX)\M') cross_hint,
 count(*) FILTER(WHERE r ~ '\m(FINANCE|DYNAINFO|MAINZSHQ|TOTALHQINFO)\M') numbered_hint,
 count(*) FILTER(WHERE r ~ '\m(EMA|LONGCROSS|HHV|LLV|SUM|FILTER)\M') semantic_hint
 FROM rules;
ROLLBACK;
\connect quantlab_strategy
BEGIN ISOLATION LEVEL REPEATABLE READ READ ONLY;
SET LOCAL statement_timeout='10s'; SET LOCAL lock_timeout='1s';
SELECT current_database(),now(),current_setting('transaction_read_only');
WITH rules AS (SELECT upper(concat_ws(' ',formula_text,buy_rule,sell_rule,risk_rule,position_rule,rebalance_rule,ranking_rule)) AS r FROM strategy_version WHERE formula_profile IN ('','quantlab_v1'))
SELECT count(*) AS records,
 count(*) FILTER(WHERE r ~ '\m(BACKSET|REFX|REFXV|BARSNEXT|ZIG|ZIGA|PEAK|TROUGH|FILTERX)\M') future_hint,
 count(*) FILTER(WHERE r ~ '\m(ZHBLOCK|ZDBLOCK|ZHBLOCKNUM|ZDBLOCKNUM|TOKENWORD)\M') account_hint,
 count(*) FILTER(WHERE r ~ '\m(HORCALC|INSORT|INSUM|CALCSTOCKINDEX)\M') cross_hint,
 count(*) FILTER(WHERE r ~ '\m(FINANCE|DYNAINFO|MAINZSHQ|TOTALHQINFO)\M') numbered_hint,
 count(*) FILTER(WHERE r ~ '\m(EMA|LONGCROSS|HHV|LLV|SUM|FILTER)\M') semantic_hint
 FROM rules;
ROLLBACK;
\connect quantlab_backtest
BEGIN ISOLATION LEVEL REPEATABLE READ READ ONLY;
SET LOCAL statement_timeout='10s'; SET LOCAL lock_timeout='1s';
SELECT current_database(),now(),current_setting('transaction_read_only');
WITH rules AS (SELECT upper(concat_ws(' ',formula,config->>'buy_rule',config->>'sell_rule',config->>'risk_rule',config->>'position_rule',config->>'rebalance_rule',config->>'ranking_rule')) AS r FROM backtest_job WHERE formula_profile IN ('','quantlab_v1'))
SELECT count(*) AS records,
 count(*) FILTER(WHERE r ~ '\m(BACKSET|REFX|REFXV|BARSNEXT|ZIG|ZIGA|PEAK|TROUGH|FILTERX)\M') future_hint,
 count(*) FILTER(WHERE r ~ '\m(ZHBLOCK|ZDBLOCK|ZHBLOCKNUM|ZDBLOCKNUM|TOKENWORD)\M') account_hint,
 count(*) FILTER(WHERE r ~ '\m(HORCALC|INSORT|INSUM|CALCSTOCKINDEX)\M') cross_hint,
 count(*) FILTER(WHERE r ~ '\m(FINANCE|DYNAINFO|MAINZSHQ|TOTALHQINFO)\M') numbered_hint,
 count(*) FILTER(WHERE r ~ '\m(EMA|LONGCROSS|HHV|LLV|SUM|FILTER)\M') semantic_hint
 FROM rules;
ROLLBACK;
