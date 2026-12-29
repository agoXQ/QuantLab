begin transaction isolation level repeatable read read only;
select tablename,indexname,indexdef from pg_indexes where schemaname='market_ingest' and tablename in ('sector_member','money_flow','daily_price','stock_trade_direction');
prepare chart_flow as 
with days as materialized (
 select trade_date as day,pre_close,close from market_ingest.daily_price
 where source='daoshare' and dataset='daily' and ts_code=$1 and trade_date between $2::date and $3::date
 and (nullif($4,'') is null or trade_date<nullif($4,'')::date)
 order by trade_date desc limit 251
),rev as materialized (
 select distinct on (dataset,trade_date) dataset,trade_date,id,withdrawn
 from market_ingest.daily_revision where source='daoshare' and trade_date in(select day from days)
 and dataset =any($8::text[])
 order by dataset,trade_date,visible_at desc,id desc
),raw as (
select trade_date,null::jsonb events,
 bool_or(dataset='top_list') top_ready,bool_or(dataset='limit_list_d') limit_ready
 from rev
 where not withdrawn group by trade_date
 ),points as (
 select day trade_date,p.close as bar_close,pre_close,raw.events,raw.top_ready,raw.limit_ready,inner_volume,outer_volume,outer_volume buy,inner_volume sell,f.super_large_net elg,f.large_net lg,f.medium_net md,f.small_net sm,f.net_amount,f.net_amount_rate,sector_rate,up,down,mkt.net_amount_rate market_rate
 from days p left join raw on raw.trade_date=day
  left join market_ingest.stock_trade_direction td on td.trade_date=day and td.source='daoshare' and td.ts_code=$1
 left join market_ingest.money_flow f on f.trade_date=day and f.source='daoshare' and f.code=$1 and f.scope='moneyflow_dc' left join market_ingest.money_flow mkt on mkt.trade_date=day and mkt.source='daoshare' and mkt.scope='moneyflow_mkt_dc' and mkt.code='' and mkt.trade_date between (select min(day) from days) and (select max(day) from days)
 left join (
 with memberships as materialized (
   select c.trade_date,c.ts_code
   from market_ingest.sector_member c
   where c.source='daoshare' and c.con_code=$1
     and c.trade_date between (select min(day) from days) and (select max(day) from days)
     and c.trade_date in (select day from days)
 ), industry as (
   select m.trade_date,max(m.ts_code) ts_code,max(l.up_num) up,max(l.down_num) down
   from memberships m
   join market_ingest.sector_label l on l.source='daoshare' and l.trade_date=m.trade_date
     and l.ts_code=m.ts_code and l.idx_type='行业板块'
   group by m.trade_date having count(*)=1
 )
 select i.trade_date member_day,i.up,i.down,s.net_amount_rate sector_rate
 from industry i
 left join market_ingest.money_flow s on s.trade_date=i.trade_date and s.code=i.ts_code
   and s.source='daoshare' and s.scope='moneyflow_ind_dc'
 ) sector on sector.member_day=p.day
 order by day desc limit 250
), projected as (
 select trade_date,bar_close,coalesce((select jsonb_object_agg(key,value) from jsonb_each(jsonb_strip_nulls(to_jsonb(p))) where key=any($5::text[])),'{}') vals,
 case when $6 then coalesce(events,'[]') else '[]' end ev,top_ready,limit_ready from points p
)
select jsonb_build_object('version',$7::text,'next',case when (select count(*) from days)>250 then min(trade_date) end,
 'units',jsonb_build_object('amount','元','volume','股','rate','%'),
 'rows',coalesce(jsonb_agg(jsonb_build_object('trade_date',trade_date,'bar_close',bar_close,'values',vals,'events',ev,'top_ready',top_ready,'limit_ready',limit_ready,
 'status',case when vals='{}' and ev='[]' then 'missing' else 'ok' end) order by trade_date),'[]')) from projected;
explain(analyze,buffers,verbose,summary) execute chart_flow('688017.SH','2025-12-29','2026-12-24','','{elg,lg,md,sm,buy,sell,net_amount_rate,sector_rate,market_rate,up,down}',false,'480','{margin_detail,cyq_perf,limit_list_d,top_list}');
rollback;
