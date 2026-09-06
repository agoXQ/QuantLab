-- Audit and remediation helper for legacy strategies created without an author.
--
-- Usage:
--   psql "$DATABASE_URL" -f scripts/audit_anonymous_strategies.sql
--
-- This script is intentionally read-only. It reports anonymous strategies and
-- prints candidate UPDATE statements only when a safe owner can be inferred
-- from related backtest jobs. Review every generated statement before running.

\echo '== Anonymous strategies summary =='
SELECT COUNT(*) AS anonymous_strategy_count
FROM strategy
WHERE COALESCE(author_id, 0) = 0;

\echo '== Anonymous strategies detail =='
SELECT
  s.id,
  s.title,
  s.status,
  s.visibility,
  s.current_version_id,
  s.created_at,
  s.updated_at,
  COUNT(DISTINCT bj.user_id) FILTER (WHERE COALESCE(bj.user_id, 0) > 0) AS distinct_backtest_users,
  MIN(bj.user_id) FILTER (WHERE COALESCE(bj.user_id, 0) > 0) AS inferred_user_id,
  COUNT(bj.id) AS related_backtest_count
FROM strategy s
LEFT JOIN backtest_job bj ON bj.strategy_id = s.id
WHERE COALESCE(s.author_id, 0) = 0
GROUP BY s.id, s.title, s.status, s.visibility, s.current_version_id, s.created_at, s.updated_at
ORDER BY s.created_at DESC, s.id DESC;

\echo '== Safe inferred ownership candidates =='
WITH candidates AS (
  SELECT
    s.id AS strategy_id,
    MIN(bj.user_id) FILTER (WHERE COALESCE(bj.user_id, 0) > 0) AS inferred_user_id,
    COUNT(DISTINCT bj.user_id) FILTER (WHERE COALESCE(bj.user_id, 0) > 0) AS distinct_user_count
  FROM strategy s
  JOIN backtest_job bj ON bj.strategy_id = s.id
  WHERE COALESCE(s.author_id, 0) = 0
  GROUP BY s.id
)
SELECT
  strategy_id,
  inferred_user_id,
  format('UPDATE strategy SET author_id = %s, updated_at = NOW() WHERE id = %s AND COALESCE(author_id, 0) = 0;', inferred_user_id, strategy_id) AS reviewed_update_sql
FROM candidates
WHERE distinct_user_count = 1 AND inferred_user_id IS NOT NULL
ORDER BY strategy_id;

\echo '== Ambiguous / manual review required =='
WITH candidates AS (
  SELECT
    s.id AS strategy_id,
    s.title,
    COUNT(DISTINCT bj.user_id) FILTER (WHERE COALESCE(bj.user_id, 0) > 0) AS distinct_user_count,
    ARRAY_AGG(DISTINCT bj.user_id) FILTER (WHERE COALESCE(bj.user_id, 0) > 0) AS candidate_user_ids
  FROM strategy s
  LEFT JOIN backtest_job bj ON bj.strategy_id = s.id
  WHERE COALESCE(s.author_id, 0) = 0
  GROUP BY s.id, s.title
)
SELECT strategy_id, title, distinct_user_count, candidate_user_ids
FROM candidates
WHERE distinct_user_count <> 1 OR candidate_user_ids IS NULL
ORDER BY strategy_id;
