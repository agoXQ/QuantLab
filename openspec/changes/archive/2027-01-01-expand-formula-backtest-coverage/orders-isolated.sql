-- Run on the disposable copy only. Missing batches are counted separately
-- from batches whose release date or constituent membership is unproven.
SELECT dataset,count(DISTINCT d),min(d),max(d),sum(h.n),
 count(*) FILTER (WHERE vis<seen OR vis<=(d+time '15:00') AT TIME ZONE 'Asia/Shanghai')
FROM history43 h JOIN cal USING(d) WHERE NOT gone GROUP BY 1 ORDER BY 1;

WITH b AS (SELECT d,count(*) n FROM bars GROUP BY d)
SELECT k,count(*) FILTER (WHERE h.id IS NULL),sum(b.n) FILTER (WHERE h.id IS NULL),
 count(*) FILTER (WHERE h.vis<=(b.d+time '09:30') AT TIME ZONE 'Asia/Shanghai')
FROM b CROSS JOIN unnest(ARRAY['stk_limit','adj_factor','daily','daily_basic','suspend_d','index_daily']) k
LEFT JOIN history43 h ON h.dataset=k AND h.d=b.d AND NOT h.gone GROUP BY 1 ORDER BY 1;

-- Must be empty. Never interpret a missing or duplicated revision as a price.
SELECT h.id FROM history43 h LEFT JOIN ix43 x USING(id)
WHERE h.dataset='index_daily'
GROUP BY h.id,h.n,h.gone,h.d
HAVING h.gone OR count(j)<>4 OR h.n<>4 OR count(DISTINCT j->>'ts_code')<>4
 OR count(*) FILTER(WHERE j->>'trade_date'=to_char(h.d,'YYYYMMDD'))<>4
UNION ALL SELECT id FROM ix43 LEFT JOIN history43 USING(id) WHERE dataset IS DISTINCT FROM 'index_daily';

SELECT sym,count(*),count(*) FILTER(WHERE price=(j->>'close')::numeric),
 max(abs(price-(j->>'close')::numeric)),
 count(*) FILTER(WHERE abs(amt-(j->>'amount')::numeric*1000)<1)
FROM bao43 JOIN history43 USING(d) JOIN ix43 USING(id)
WHERE sym=j->>'ts_code' GROUP BY 1 ORDER BY 1;

SELECT count(*),count(*) FILTER(WHERE b.price=p.bao),max(abs(p.sina-b.price))
FROM pair43 p JOIN bao43 b USING(d) WHERE b.sym='000300.SH';

-- Six additional retrospective intervals reviewed AFTER fixing the trading
-- panel. Do not feed them into an existing run or change historical clocks.
WITH bounds(code,lo,hi,expected) AS (VALUES
 ('000792',date '2020-04-30',date '2021-08-09',311),
 ('300353',date '2020-02-03',date '2020-02-11',7),
 ('300397',date '2020-02-03',date '2020-02-04',2),
 ('600226',date '2020-04-30',date '2020-06-01',20),
 ('600589',date '2020-04-30',date '2020-06-01',20),
 ('600816',date '2020-03-31',date '2020-05-29',40)
)
SELECT a.code,a.expected,count(*),count(DISTINCT t.d),
 count(*) FILTER (WHERE c.stops=0 AND c.misc=0 AND c.trading IS NOT TRUE
 AND c.verdict IS DISTINCT FROM 'CONFLICT' AND b.code IS NULL)
FROM bounds a JOIN cal t ON t.d BETWEEN a.lo AND a.hi
LEFT JOIN checks c ON c.code=a.code AND c.d=t.d
LEFT JOIN bars b ON b.code=a.code AND b.d=t.d
GROUP BY a.code,a.expected ORDER BY 1;
