-- Verify the fixed 2020–2026 CSI 300 window and the three original four-index batches.
-- Read-only. Healthy gives 1697/1697, 12/12, zero gaps. No source credentials.
BEGIN READ ONLY;
SET LOCAL statement_timeout='8s';
SET LOCAL lock_timeout='1s';
SET LOCAL TIME ZONE 'Asia/Shanghai';
WITH calendar AS (
  SELECT trade_date FROM trading_calendar WHERE is_open AND trade_date BETWEEN DATE '2020-01-01' AND DATE '2026-12-31'
  UNION SELECT trade_date FROM market_ingest.session WHERE source='daoshare' AND is_open AND trade_date BETWEEN DATE '2020-01-01' AND DATE '2026-12-31'
), expected AS (
  SELECT trade_date, '000300.SH'::text AS symbol FROM calendar
  UNION SELECT d, symbol FROM (VALUES (DATE '2020-01-02'),(DATE '2020-01-03'),(DATE '2020-01-06')) dates(d)
  CROSS JOIN (VALUES ('000300.SH'),('000001.SH'),('399001.SZ'),('399006.SZ')) codes(symbol)
), checked AS (
  SELECT e.trade_date,e.symbol,e.trade_date IN ('2020-01-02','2020-01-03','2020-01-06') AS target,
  COALESCE(b.status='complete' AND b.field_version>=1 AND r.revision_scope='full' AND NOT r.withdrawn
    AND p.close>0 AND p.close::text NOT IN ('NaN','Infinity') AND matched.n=1 AND matched.price=p.close,false) AS ok
  FROM expected e
  LEFT JOIN market_ingest.batch b ON b.source='daoshare' AND b.dataset='index_daily' AND b.trade_date=e.trade_date
  LEFT JOIN market_ingest.daily_price p ON p.source='daoshare' AND p.dataset='index_daily' AND p.trade_date=e.trade_date AND p.ts_code=e.symbol
  LEFT JOIN LATERAL (SELECT id,revision_scope,withdrawn FROM market_ingest.daily_revision WHERE source='daoshare' AND dataset='index_daily'
   AND trade_date=e.trade_date AND visible_at<=now() ORDER BY visible_at DESC,id DESC LIMIT 1) r ON true
  LEFT JOIN LATERAL (SELECT count(*) n,min(CASE WHEN jsonb_typeof(payload->'close')='number' THEN (payload->>'close')::numeric END) AS price
   FROM market_ingest.daily_revision_row WHERE revision_id=r.id AND object_code=e.symbol) matched ON true
)
SELECT now() checked_at,(SELECT count(*) FROM calendar) AS open_days,
 count(*) FILTER(WHERE symbol='000300.SH' AND ok) AS verified_csi300,
 count(*) FILTER(WHERE target AND ok) AS verified_12,
 count(*) FILTER(WHERE NOT ok) AS gaps,
 array_agg(DISTINCT trade_date ORDER BY trade_date) FILTER(WHERE NOT ok) AS gap_dates
FROM checked;
ROLLBACK;
