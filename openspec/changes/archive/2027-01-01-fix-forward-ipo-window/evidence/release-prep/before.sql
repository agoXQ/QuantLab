\set ON_ERROR_STOP on
SET default_transaction_read_only = on;
SET statement_timeout = '5s';
SET lock_timeout = '1500ms';
SET timezone = 'Asia/Shanghai';
-- Keep the baseline in this server-local psql session. Do not use echo or query logging.
WITH original AS (
 SELECT a.id, a.revision AS rev, s.digest, a.due::date AS day,
  (SELECT md5(coalesce(string_agg(to_jsonb(d)::text,',' ORDER BY d.day),'')) FROM forward_daily d WHERE d.account_id=a.id AND d.day<a.due::date) AS prior,
  NOT EXISTS(SELECT FROM forward_daily d WHERE d.account_id=a.id AND d.day=a.due::date) AND
  NOT EXISTS(SELECT FROM forward_events e WHERE e.account_id=a.id AND e.day=a.due::date AND e.phase='close') AS clean
 FROM forward_accounts a JOIN forward_snapshots s ON s.account_id=a.id
 WHERE a.blocked LIKE '%窗口行情 301698 %' AND a.phase='close' AND a.due<=now()
)
SELECT coalesce(jsonb_agg(to_jsonb(o)), '[]'::jsonb) AS cohort FROM original o
\gset
