-- Disposable PostgreSQL ONLY. Three panels stay separate. No user or account data.
-- quotes DB. raw44.prices(code,d,o,h,l,c,v,a) = positive volume A stock quotes.
-- list45(code,first_day,last_day) comes from .BJ stock_basic listing intervals.
-- halt45(code,d,kind,timing) is the latest full, nonwithdrawn suspend_d projection,
-- not opening-time evidence. trading_calendar(trade_date,is_open) is the tested calendar.
CREATE VIEW listed45 AS
 SELECT p.* FROM raw44.prices p LEFT JOIN list45 l USING(code)
 WHERE p.code NOT LIKE '920%' OR (p.d>=first_day AND (last_day IS NULL OR p.d<=last_day));
CREATE TABLE stops45 AS
 WITH cand AS (
  SELECT code,d FROM halt45 GROUP BY code,d
  HAVING bool_and(kind='S' AND coalesce(timing,'')='') AND count(kind)=count(*)
 )
 SELECT s.code,s.d FROM cand s
 JOIN trading_calendar t ON t.trade_date=s.d AND t.is_open
 JOIN (SELECT code,min(d) lo,max(d) hi FROM listed45 GROUP BY 1) b
   ON b.code=s.code AND s.d BETWEEN lo AND hi
 WHERE NOT EXISTS (SELECT FROM listed45 p WHERE p.code=s.code AND p.d=s.d);

-- names DB. Copy listed45 to raw44.prices, the same halt45 and open calendar,
-- and stock_basic to security(stock_code,exchange,asset_type,list_date,delist_date).
-- Check the only unresolved security BEFORE filtering. No automatic alias inference.
SELECT code,count(*),min(d),max(d) FROM raw44.prices LEFT JOIN security ON stock_code=code
 WHERE stock_code IS NULL OR d<list_date OR d>delist_date GROUP BY code;
SELECT count(*) matched,count(*) FILTER(WHERE (a.o,a.h,a.l,a.c,a.v,a.a)=(b.o,b.h,b.l,b.c,b.v,b.a)) identical
 FROM raw44.prices a JOIN raw44.prices b USING(d) WHERE a.code='300114' AND b.code='302132';
create or replace view raw44.bars as select p.* from raw44.prices p join security s on s.stock_code=p.code where p.d>=s.list_date and (s.delist_date is null or p.d<=s.delist_date);
create or replace view raw44.market_bar as select code stock_code,d trade_date,'day'::text period,o open_price,h high_price,l low_price,c close_price,v volume,a amount,'tushare-daily-raw-v1'::text data_version from raw44.bars;
select count(*),count(distinct code),count(distinct d) from raw44.bars;select dataset,count(*),max(trade_date) from market_ingest.daily_revision group by dataset;
create table stops48 as with cand as (select code,d from halt45 group by code,d having bool_and(kind='S' and coalesce(timing,'')='') and count(kind)=count(*))
select s.code,s.d from cand s join trading_calendar t on t.trade_date=s.d and t.is_open join security k on k.stock_code=s.code and s.d>=k.list_date and (k.delist_date is null or s.d<k.delist_date) where not exists(select from raw44.prices p where p.code=s.code and p.d=s.d) and exists(select from raw44.prices p where p.code=s.code and p.d>=k.list_date and p.d<s.d);create unique index on stops48(code,d);select count(*),count(distinct code) from stops48;select count(*) from stops48 where (code,d) in (('000587','2023-02-03'),('000005','2024-03-07'));
SET work_mem='96MB';create unlogged table namegap49 as with proj as(select r.trade_date d,o.object_code symbol from market_ingest.daily_revision r join market_ingest.daily_revision_row o on o.revision_id=r.id where dataset in ('bak_basic','bak_daily_name','szse_margin_name') and not withdrawn and revision_scope='full' and payload->>'name'<>'' and visible_at < (trade_date+1)::timestamp at time zone 'Asia/Shanghai') select p.code,p.d,s.exchange from raw44.bars p join security s on p.code=s.stock_code left join proj n on p.d=n.d and n.symbol=p.code||case s.exchange when 'BSE' then '.BJ' when 'SSE' then '.SH' when 'SZSE' then '.SZ' end where n.symbol is null;
select exchange,count(*),count(distinct code),count(distinct d),min(d),max(d) from namegap49 group by 1;select d,count(*) from namegap49 group by 1 order by 2 desc limit 13;select count(*) from namegap49 where code='300750';

-- names DB after the 102-session suspend_d pull.
create table extra50 as select left(o.object_code,6) code,r.trade_date d, payload->>'suspend_type' kind,payload->>'suspend_timing' timing from market_ingest.daily_revision r join market_ingest.daily_revision_row o on r.id=o.revision_id where dataset='suspend_d' and not r.withdrawn and r.revision_scope='full' and not exists(select from halt45 h where h.d=r.trade_date);
select count(*),count(distinct d) from extra50;
create table stops50 as with cand as (select code,d from (select * from halt45 union all select * from extra50) h group by code,d having bool_and(kind='S' and coalesce(timing,'')='') and count(kind)=count(*))
select s.code,s.d from cand s join raw44.trading_calendar t on t.trade_date=s.d and t.is_open join security k on k.stock_code=s.code and s.d>=k.list_date and (k.delist_date is null or s.d<k.delist_date) where not exists(select from raw44.prices p where p.code=s.code and p.d=s.d) and exists(select from raw44.prices p where p.code=s.code and p.d>=k.list_date and p.d<s.d);create unique index on stops50(code,d);select count(*),count(distinct code) from stops50;select count(*) from stops50 where (code,d) in (('000587','2023-02-03'),('000005','2024-03-07'));
select code,min(d),max(d),count(*) from stops50 where code in ('600074','600255','000018') and d<'2020-06-03' group by code;
select count(*) from stops48 a where not exists(select from stops50 b where a.code=b.code and a.d=b.d);

-- BSE public mapping https://www.bse.cn/service/code_mapping.html .
-- Limit this standalone replay to the 16 effective aliases. To re-audit the
-- candidate list, check all other old symbols and confirm zero new matches.
create temp table bse45(prior text unique,present text primary key,first_day date);
insert into bse45 values
('831039','920039','2021-08-18'),
('430090','920090','2021-08-09'),
('832171','920171','2021-11-15'),
('835174','920174','2021-08-20'),
('430198','920198','2020-07-27'),
('836239','920239','2021-02-09'),
('836263','920263','2020-07-27'),
('835305','920305','2021-08-26'),
('834415','920415','2020-07-27'),
('831526','920526','2022-12-22'),
('839680','920680','2021-11-15'),
('871753','920753','2022-10-31'),
('872808','920808','2022-11-18'),
('831856','920856','2020-12-25'),
('831961','920961','2020-07-27'),
('830964','920964','2020-07-27');
create table stops51 as with feed as (select coalesce(m.present,h.code) code,d,kind,timing from (select * from halt45 union all select * from extra50) h left join bse45 m on h.code=m.prior and d>=m.first_day and d<'2025-10-09'),cand as (select code,d from feed group by code,d having bool_and(kind='S' and coalesce(timing,'')='') and count(kind)=count(*))
select s.code,s.d from cand s join raw44.trading_calendar t on t.trade_date=s.d and t.is_open join security k on k.stock_code=s.code and s.d>=k.list_date and (k.delist_date is null or s.d<k.delist_date) where not exists(select from raw44.prices p where p.code=s.code and p.d=s.d) and exists(select from raw44.prices p where p.code=s.code and p.d>=k.list_date and p.d<s.d);create unique index on stops51(code,d);select count(*) from stops50 a where not exists(select from stops51 b where a.code=b.code and a.d=b.d); select count(*),count(distinct code),min(d),max(d) from stops51 a where not exists(select from stops50 b where a.code=b.code and a.d=b.d);select count(*) from stops51 where code='920680' and d='2025-06-27';

-- Additional disjoint issuer evidence. See identity-evidence.md for source notices.
create table stops52 as select code,d from stops51 union select '000792',trade_date from raw44.trading_calendar t where t.is_open and t.trade_date between '2020-04-30' and '2021-08-09' and not exists(select from raw44.prices b where b.code='000792' and b.d=t.trade_date) and not exists(select from halt45 h where h.code='000792' and h.d=t.trade_date and (h.kind is distinct from 'S' or coalesce(h.timing,'')<>''));create unique index on stops52(code,d);select count(*) from stops52 where code='000792' and d between '2020-04-30' and '2021-08-09';
