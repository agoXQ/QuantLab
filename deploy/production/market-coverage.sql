-- Run against quantlab_market_data after the calendar has been loaded.
-- Missing includes sessions that have never been attempted.
WITH datasets(dataset, available_from) AS (
    VALUES ('daily', date '2020-01-01'),
           ('index_daily', date '2020-01-01'),
           ('daily_basic', date '2020-01-01'),
           ('bak_daily', date '2020-01-01'),
           ('stk_limit', date '2020-01-01'),
           ('stock_st', date '2020-01-01'),
           ('suspend_d', date '2020-01-01'),
           ('fund_daily', date '2020-01-01'),
           ('etf_share_size', date '2020-01-01'),
           ('dc_daily', date '2020-01-01'),
           ('dc_index', date '2020-01-01'),
           ('dc_member', date '2020-01-01'),
           ('moneyflow_mkt_dc', date '2023-07-03'),
           ('moneyflow_ind_dc', date '2023-09-12'),
           ('moneyflow_dc', date '2023-09-11')
),
cutoff AS (
    SELECT (now() AT TIME ZONE 'Asia/Shanghai')::date -
           CASE WHEN (now() AT TIME ZONE 'Asia/Shanghai')::time < time '19:00'
                THEN 1 ELSE 0 END AS last_day
)
SELECT d.dataset,
       count(*) AS expected_sessions,
       count(*) FILTER (WHERE state.complete) AS complete,
       count(*) FILTER (WHERE b.status = 'complete' AND NOT state.complete) AS needs_field_backfill,
       count(*) FILTER (WHERE b.status IS NOT NULL AND b.status <> 'complete') AS attempted_pending,
       count(*) FILTER (WHERE b.status IS NULL) AS unattempted,
       min(s.trade_date) FILTER (WHERE NOT state.complete) AS first_gap,
       max(s.trade_date) FILTER (WHERE NOT state.complete) AS latest_gap,
       max(s.trade_date) FILTER (WHERE state.complete) AS latest_complete
FROM datasets d
CROSS JOIN cutoff c
JOIN market_ingest.session s ON s.source = 'daoshare' AND s.is_open
    AND s.trade_date BETWEEN d.available_from AND c.last_day
LEFT JOIN market_ingest.batch b ON b.source = s.source AND b.dataset = d.dataset
    AND b.trade_date = s.trade_date
CROSS JOIN LATERAL (
    SELECT coalesce(b.status = 'complete' AND b.field_version >=
        CASE WHEN d.dataset IN ('daily_basic','moneyflow_dc') THEN 2 ELSE 1 END, false) AS complete
) state
GROUP BY d.dataset
ORDER BY d.dataset;

SELECT dataset, count(*) AS reference_entries, max(refreshed_at) AS last_refresh
FROM market_ingest.security_reference
WHERE source = 'daoshare'
GROUP BY dataset
ORDER BY dataset;
