BEGIN READ ONLY;
SET LOCAL statement_timeout='8s';
SET LOCAL lock_timeout='1s';
SET LOCAL TIME ZONE 'Asia/Shanghai';
SELECT now() AS checked_at, current_database(), current_setting('transaction_read_only');
SELECT min(trade_date),max(trade_date),count(*) AS open_count FROM trading_calendar WHERE is_open AND trade_date<=current_date;
SELECT min(trade_date),max(trade_date),count(*) AS open_count FROM market_ingest.session WHERE source='daoshare' AND is_open AND trade_date<=current_date;
SELECT min(trade_date),max(trade_date),count(*) AS rows,count(DISTINCT trade_date) AS days FROM market_ingest.daily_price WHERE source='daoshare' AND dataset='index_daily' AND ts_code='000300.SH';
WITH dates AS (SELECT trade_date FROM trading_calendar WHERE is_open AND trade_date BETWEEN date '2020-01-01' AND current_date UNION SELECT trade_date FROM market_ingest.session WHERE source='daoshare' AND is_open AND trade_date BETWEEN date '2020-01-01' AND current_date),
coverage AS (SELECT d.trade_date, s.is_open AS source_open, c.is_open AS public_open, b.status AS batch_status, p.close>0 AND p.close::text NOT IN ('NaN','Infinity') AS ok FROM dates d LEFT JOIN market_ingest.session s ON s.source='daoshare' AND s.trade_date=d.trade_date LEFT JOIN trading_calendar c ON c.trade_date=d.trade_date LEFT JOIN market_ingest.batch b ON b.source='daoshare' AND b.dataset='index_daily' AND b.trade_date=d.trade_date LEFT JOIN market_ingest.daily_price p ON p.source='daoshare' AND p.dataset='index_daily' AND p.ts_code='000300.SH' AND p.trade_date=d.trade_date)
SELECT extract(year from trade_date) AS yr, count(*) AS expected, count(*) FILTER(WHERE ok) AS valid, count(*) FILTER(WHERE batch_status='complete') AS complete, count(*) FILTER(WHERE source_open IS DISTINCT FROM public_open) AS calendar_diff, min(trade_date) FILTER(WHERE NOT coalesce(ok,false)) AS first_gap, max(trade_date) FILTER(WHERE NOT coalesce(ok,false)) AS last_gap, max(trade_date) FILTER(WHERE ok) AS latest FROM coverage GROUP BY 1 ORDER BY 1;
ROLLBACK;

BEGIN READ ONLY;
SET LOCAL statement_timeout='8s';
SET LOCAL lock_timeout='1s';
SET LOCAL TIME ZONE 'Asia/Shanghai';
SELECT now(),current_setting('transaction_read_only');
SELECT s.trade_date,b.status,b.attempts,b.last_attempt_at,b.row_count,array_agg(p.ts_code order by p.ts_code) FILTER (WHERE p.close>0) AS present FROM market_ingest.session s LEFT JOIN market_ingest.batch b ON b.source=s.source AND b.dataset='index_daily' AND b.trade_date=s.trade_date LEFT JOIN market_ingest.daily_price p ON p.source=s.source AND p.dataset='index_daily' AND p.trade_date=s.trade_date WHERE s.is_open AND s.source='daoshare' AND s.trade_date BETWEEN '2020-01-01' AND '2020-01-07' GROUP BY 1,2,3,4,5 ORDER BY 1;
SELECT dataset,ts_code,count(*) FILTER (WHERE close>0),min(trade_date),max(trade_date) FROM market_ingest.daily_price WHERE source='daoshare' AND dataset='index_daily' AND ts_code IN ('000001.SH','000300.SH','399001.SZ','399006.SZ') GROUP BY 1,2 ORDER BY 2;
SELECT dataset,trade_date,revision_scope,withdrawn,count(*) FROM market_ingest.daily_revision WHERE source='daoshare' AND dataset IN ('index_daily','bao_index_close','bao_index_close/000300.SH') AND trade_date BETWEEN '2020-01-02' AND '2020-01-06' GROUP BY 1,2,3,4 ORDER BY 1,2;
SELECT budget_date,calls FROM market_ingest.request_budget WHERE budget_date>=current_date-1 AND source='daoshare';
SELECT min(trade_date),max(trade_date),count(*) FROM market_ingest.daily_price WHERE source='daoshare' AND dataset='index_daily' AND ts_code='000300.SH' AND trade_date BETWEEN '2025-12-26' AND '2026-12-25' AND close>0;
ROLLBACK;

BEGIN READ ONLY;
SET LOCAL statement_timeout='8s';
SET LOCAL lock_timeout='1s';
SET LOCAL TIME ZONE 'Asia/Shanghai';
SELECT now(),current_setting('transaction_read_only');
WITH d AS (SELECT s.trade_date, b.status,b.field_version,b.last_attempt_at,
 EXISTS(SELECT 1 FROM market_ingest.daily_revision r WHERE r.source='daoshare' AND r.dataset='index_daily' AND r.trade_date=s.trade_date) AS revision
 FROM market_ingest.session s LEFT JOIN market_ingest.batch b ON b.source=s.source AND b.dataset='index_daily' AND b.trade_date=s.trade_date
 WHERE s.source='daoshare' AND s.is_open AND s.trade_date BETWEEN date '2020-01-01' AND current_date),
 q AS (SELECT trade_date,case when status='complete' and field_version>=1 and revision then 'complete' when status='complete' or status is null then 'untried' when last_attempt_at>=now()-interval '7 days' then 'cooldown' else 'retry' end state,last_attempt_at FROM d)
SELECT state,count(*),min(trade_date),max(trade_date),count(*) filter(where last_attempt_at::date=current_date) AS attempted_today FROM q GROUP BY 1;
SELECT min(trade_date),max(trade_date),count(*) FROM market_ingest.session WHERE source='daoshare' AND trade_date BETWEEN date '2020-01-01' AND '2026-12-31';
WITH d AS (select trade_date from market_ingest.session where source='daoshare' and is_open and trade_date between '2020-01-01' and current_date),
r AS (select d.trade_date,x.id,x.revision_scope,x.withdrawn from d left join lateral(select id,revision_scope,withdrawn from market_ingest.daily_revision where source='daoshare' and dataset='index_daily' and trade_date=d.trade_date and visible_at<=now() order by visible_at desc,id desc limit 1)x on true)
SELECT count(*) as expected,count(id) as with_revision,count(*) filter(where withdrawn) as withdrawn,count(*) filter(where revision_scope='full') as full_days,count(*) filter(where revision_scope='full' and not withdrawn and o.payload is not null and (o.payload->>'close')::numeric=p.close and p.close>0) as verified_close
FROM r LEFT JOIN market_ingest.daily_revision_row o on o.revision_id=r.id and o.object_code='000300.SH' LEFT JOIN market_ingest.daily_price p on p.source='daoshare' and p.dataset='index_daily' and p.ts_code='000300.SH' and p.trade_date=r.trade_date;
ROLLBACK;
