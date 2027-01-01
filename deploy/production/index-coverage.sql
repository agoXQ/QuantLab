-- Read-only companion to market-coverage.sql. The Shanghai close cutoff
-- follows the existing monitor. Count open sessions even without a batch.
WITH days AS (
    SELECT s.trade_date,
           CASE WHEN b.status IS NULL AND p.ts_code IS NULL THEN 'no_batch'
                WHEN b.status IS DISTINCT FROM 'complete' OR b.field_version<1 THEN 'batch_not_ready'
                WHEN p.ts_code IS NULL THEN 'missing_code'
                WHEN r.id IS NULL THEN 'no_revision'
                WHEN r.withdrawn THEN 'withdrawn'
                WHEN r.revision_scope<>'full' THEN 'partial'
                WHEN o.n<>1 THEN 'revision_object_count'
                WHEN p.close IS NULL OR p.close NOT BETWEEN 4.9406564584124654e-324::numeric AND 1.7976931348623157e308::numeric THEN 'invalid_close'
                WHEN o.price IS DISTINCT FROM p.close THEN 'projection_mismatch'
                ELSE 'valid' END AS state
    FROM market_ingest.session s
    LEFT JOIN market_ingest.batch b ON b.source=s.source AND b.dataset='index_daily'
      AND b.trade_date=s.trade_date
    LEFT JOIN market_ingest.daily_price p ON p.source=s.source AND p.dataset='index_daily'
      AND p.trade_date=s.trade_date AND p.ts_code='000300.SH'
    LEFT JOIN LATERAL (
        SELECT id, revision_scope, withdrawn
        FROM market_ingest.daily_revision
        WHERE source='daoshare' AND dataset='index_daily' AND trade_date=p.trade_date
          AND visible_at<=statement_timestamp()
        ORDER BY visible_at DESC,id DESC LIMIT 1
    ) r ON true
    LEFT JOIN LATERAL (
        SELECT count(*) AS n, min(CASE WHEN jsonb_typeof(payload->'close')='number'
                                          THEN (payload->>'close')::numeric END) AS price
        FROM market_ingest.daily_revision_row
        WHERE revision_id=r.id AND object_code='000300.SH'
    ) o ON true
    WHERE s.source='daoshare' AND s.is_open AND s.trade_date BETWEEN DATE '2020-01-01'
      AND ((now() AT TIME ZONE 'Asia/Shanghai') - interval '19 hours')::date
)
SELECT count(*) AS expected, count(*) FILTER (WHERE state='valid') AS verified,
       count(*) FILTER (WHERE state IN ('no_batch','missing_code')) AS missing,
       count(*) FILTER (WHERE state NOT IN ('valid','no_batch','missing_code')) AS invalid,
       min(trade_date) FILTER (WHERE state<>'valid') AS first_gap,
       max(trade_date) FILTER (WHERE state<>'valid') AS last_gap,
       coalesce(jsonb_object_agg(to_char(trade_date,'YYYY-MM-DD'),state)
                FILTER (WHERE state<>'valid'), '{}'::jsonb) AS gaps
FROM days;
