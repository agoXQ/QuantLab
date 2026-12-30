\set ON_ERROR_STOP on
begin read only;
set local statement_timeout='8s';
with prior as (select trade_date from trading_calendar where is_open and trade_date<'2025-12-26' order by trade_date desc limit 59),
days as (select trade_date from prior union select trade_date from trading_calendar where is_open and trade_date between '2025-12-26' and '2026-12-30'),
pub as (select distinct on (r.trade_date,r.dataset) r.trade_date,r.dataset,r.id,r.withdrawn,r.revision_scope from market_ingest.daily_revision r join days d using(trade_date)
where r.source='daoshare' and r.dataset in ('index_daily','index_daily_major','bao_index_close','bao_index_close/000300.SH') and r.visible_at<=((r.trade_date+time '23:59:59.999999') at time zone 'Asia/Shanghai') order by r.trade_date,r.dataset,r.visible_at desc,r.id desc),
q as (select d.trade_date,min((o.payload->>'close')::numeric) lo,max((o.payload->>'close')::numeric) hi from days d left join pub p using(trade_date) left join market_ingest.daily_revision_row o on o.revision_id=p.id and not p.withdrawn and p.revision_scope='full' and o.object_code='000300.SH' group by 1),
checked as (select q.*,lo>0 and hi=lo ok,exists(select 1 from market_ingest.daily_price x where x.ts_code='000300.SH' and x.source='daoshare' and x.trade_date=q.trade_date and x.dataset='index_daily' and x.close>0) raw, exists(select 1 from bao_history_v1.latest x where x.symbol='sh.000300' and x.trade_date=q.trade_date and x.verdict='INDEX_MATCH') paired from q),
scopes as (select 'replay' scope,* from checked where trade_date<='2026-12-25' union all (select 'last60',* from checked order by trade_date desc limit 60) union all (select 'prior59',* from checked order by trade_date desc limit 59))
select scope,min(trade_date),max(trade_date),count(*),count(*) filter(where ok),count(*) filter(where raw),count(*) filter(where paired),min(trade_date)filter(where ok is not true),max(trade_date)filter(where ok is not true),count(*)filter(where lo<>hi) from scopes group by 1;
select dataset,count(*),min(trade_date),max(trade_date) from market_ingest.daily_revision where source='daoshare' and trade_date>='2026-09-01' and dataset in ('index_daily','index_daily_major','bao_index_close','bao_index_close/000300.SH') group by 1;
rollback;
