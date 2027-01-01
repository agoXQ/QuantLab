-- Read-only source queries for orders-evidence.md. Stream each result to
-- the named table on an isolated copy only. Do not attach account schemas.
-- The separate calls are not a shared production snapshot. Reconcile all
-- row counts and revision IDs on the copy before comparing observations.

-- history43(id bigint,dataset text,d date,seen timestamptz,vis timestamptz,n int,gone boolean)
SELECT id,dataset,trade_date,observed_at,visible_at,row_count,withdrawn
FROM market_ingest.daily_revision
WHERE source='daoshare' AND trade_date BETWEEN '2020-01-02' AND '2026-06-22'
 AND dataset IN ('daily','adj_factor','index_daily','index_daily_major','index_weight',
  'tdx_member','tdx_index','tdx_daily','sw_daily','dc_member','daily_basic',
  'stk_limit','stock_st','dividend','namechange','suspend_d','bak_daily');

-- ix43(id bigint,j jsonb). Expect four rows. Return one extra to detect overflow.
SELECT r.id,o.payload
FROM market_ingest.daily_revision r
CROSS JOIN LATERAL (
 SELECT payload FROM market_ingest.daily_revision_row WHERE revision_id=r.id LIMIT 5
) o
WHERE r.source='daoshare' AND r.trade_date BETWEEN '2020-01-02' AND '2026-06-22'
 AND r.dataset='index_daily';

-- bao43(d date,sym text,price numeric,amt numeric,seen timestamptz,primary key(d,sym))
SELECT trade_date,substr(symbol,4)||'.'||upper(left(symbol,2)),bar->>3,bar->>5,collected_at
FROM bao_history_v1.latest
WHERE symbol IN ('sh.000300','sh.000001','sz.399006','sz.399001')
 AND trade_date BETWEEN '2020-01-02' AND '2026-06-22';

-- pair43(d date primary key,bao numeric,sina numeric,seen timestamptz)
SELECT trade_date,bao,sina,verified_at FROM bao_history_v1.hs300_pair
WHERE is_open AND trade_date BETWEEN '2020-01-02' AND '2025-06-20';
