with sessions as materialized (
 select trade_date from trading_calendar where is_open and trade_date between '2025-09-25' and '2026-12-11'
 ), latest as (
 select distinct on (trade_date) trade_date,id,withdrawn,revision_scope
 from market_ingest.daily_revision where source='daoshare' and dataset='index_daily'
 and trade_date between '2025-09-25' and '2026-12-11' order by trade_date,id desc
 ), feed as (
 select trade_date,object_code,payload->>'close' price from latest join market_ingest.daily_revision_row on revision_id=id
 where not withdrawn and revision_scope='full'),
 matches as (
 select s.trade_date,c.symbol,a.verdict,((a.bar->>3)::float8=f.price::float8 and f.price::float8>0 and a.digest~'^[0-9a-fA-F]{64}$') ok
 from sessions s cross join (values ('sh.000001'),('sh.000300')) c(symbol) left join bao_history_v1.latest a on a.trade_date=s.trade_date
 and a.symbol=c.symbol and a.is_index and a.verdict in ('INDEX_OBSERVED','INDEX_MATCH')
 left join feed f on f.trade_date=s.trade_date and f.object_code=substring(a.symbol,4)||'.SH')
select symbol,count(*),count(distinct trade_date),count(*)filter(where ok),min(trade_date)filter(where ok is not true),count(*)filter(where trade_date>='2026-10-09' and ok),count(*)filter(where trade_date>='2026-10-09' and ok is not true) from matches group by 1;

