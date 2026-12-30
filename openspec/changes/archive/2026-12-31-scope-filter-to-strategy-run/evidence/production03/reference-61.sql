\set ON_ERROR_STOP on
begin read only;
set local statement_timeout='8s';
set local lock_timeout='1s';
with prior as (select trade_date from trading_calendar where is_open and trade_date<'2025-12-26' order by trade_date desc limit 60),
days as (select trade_date from prior union select trade_date from trading_calendar where is_open and trade_date between '2025-12-26' and '2026-12-30'),
pub as (select distinct on (r.trade_date,r.dataset) r.trade_date,r.dataset,r.id,r.withdrawn,r.revision_scope from market_ingest.daily_revision r join days d using(trade_date)
where r.source='daoshare' and r.dataset in ('index_daily','index_daily_major','bao_index_close','bao_index_close/000300.SH') and r.visible_at<=((r.trade_date+time '23:59:59.999999') at time zone 'Asia/Shanghai') order by r.trade_date,r.dataset,r.visible_at desc,r.id desc),
q as (select d.trade_date,min((o.payload->>'close')::numeric) lo,max((o.payload->>'close')::numeric) hi from days d left join pub p using(trade_date) left join market_ingest.daily_revision_row o on o.revision_id=p.id and not p.withdrawn and p.revision_scope='full' and o.object_code='000300.SH' group by 1),
latest as (select distinct on (trade_date) trade_date,id,withdrawn,revision_scope from market_ingest.daily_revision where source='daoshare' and dataset='index_daily' and trade_date between '2025-09-25' and '2026-12-11' order by trade_date,id desc),
paired as (select l.trade_date,(o.payload->>'close')::float8 px from latest l join market_ingest.daily_revision_row o on o.revision_id=l.id and o.object_code='000300.SH' join bao_history_v1.latest a on a.trade_date=l.trade_date and a.symbol='sh.000300' and a.is_index and a.verdict in ('INDEX_OBSERVED','INDEX_MATCH') and a.digest~'^[0-9a-fA-F]{64}$' where not l.withdrawn and l.revision_scope='full' and (a.bar->>3)::float8=(o.payload->>'close')::float8 and (a.bar->>3)::float8>0),
daily as (select q.trade_date,lo,hi,px,(lo>0 and lo=hi) is_current,case when px is null then lo>0 and hi=lo when lo is null then true else lo=hi and lo::float8=px end proposed from q left join paired using(trade_date)),
w as (select *,count(*)filter(where proposed)over(order by trade_date rows between 60 preceding and current row) n from daily)
select count(*),count(*)filter(where is_current),count(px),count(*)filter(where proposed),count(*)filter(where trade_date between '2025-12-26' and '2026-12-25'),count(*)filter(where trade_date between '2025-12-26' and '2026-12-25' and n=61),count(*)filter(where trade_date>='2026-10-08' and proposed) from w;
rollback;
