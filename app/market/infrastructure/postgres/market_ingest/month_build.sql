-- One statement sees the same input snapshot across all trading days.
with days as materialized (
 select trade_date,ts_code,close,pre_close from market_ingest.daily_price
 where source='daoshare' and dataset='daily' and trade_date >= $1::date and trade_date < $1::date+interval '1 month'
), rev as materialized (
 select distinct on(dataset,trade_date) dataset,trade_date,id,withdrawn
 from market_ingest.daily_revision
 where source='daoshare' and dataset in ('cyq_perf','margin_detail','top_list','limit_list_d')
 and trade_date >= $1::date and trade_date < $1::date+interval '1 month'
 order by dataset,trade_date,visible_at desc,id desc
), ready as (
 select trade_date,bool_or(dataset='top_list') top_ready,bool_or(dataset='limit_list_d') limit_ready
 from rev where not withdrawn group by trade_date
), raw as materialized (
 select r.trade_date,o.object_code ts_code,
 max((payload->>'cost_15pct')::numeric) c15,max((payload->>'cost_50pct')::numeric) c50,
 max((payload->>'cost_85pct')::numeric) c85,max((payload->>'winner_rate')::numeric) winner,
 max((payload->>'rzmre')::numeric-(payload->>'rzche')::numeric) margin,max((payload->>'rzye')::numeric) balance
 from rev r cross join lateral (
  select object_code,payload from market_ingest.daily_revision_row where revision_id=r.id offset 0
 ) o where not withdrawn and dataset in ('cyq_perf','margin_detail')
 group by r.trade_date,o.object_code
), industries as materialized (
 select c.trade_date,c.con_code ts_code,max(c.ts_code) sector,max(l.up_num) up,max(l.down_num) down
 from market_ingest.sector_label l cross join lateral (
  select trade_date,ts_code,con_code from market_ingest.sector_member
  where source=l.source and trade_date=l.trade_date and ts_code=l.ts_code offset 0
 ) c
 where l.source='daoshare' and l.idx_type='行业板块'
 and l.trade_date >= $1::date and l.trade_date < $1::date+interval '1 month'
 group by c.trade_date,c.con_code having count(*)=1
), points as (
 select d.ts_code,d.trade_date,d.close bar_close,d.pre_close,m.turnover_rate,m.turnover_rate_f turnover,
 m.pe_ttm pe,m.pe_ttm,m.pb,m.ps_ttm,m.dv_ratio,m.total_mv*10000 market_cap,m.circ_mv*10000 float_market_cap,
 td.inner_volume,td.outer_volume,td.outer_volume buy,td.inner_volume sell,
 f.super_large_net elg,f.large_net lg,f.medium_net md,f.small_net sm,f.net_amount,f.net_amount_rate,
 s.net_amount_rate sector_rate,i.up,i.down,mkt.net_amount_rate market_rate,
 r.c15,r.c50,r.c85,r.winner,r.margin,r.balance,a.top_ready,a.limit_ready
 from days d
 left join ready a using(trade_date)
 left join raw r using(trade_date,ts_code)
 left join industries i using(trade_date,ts_code)
 left join market_ingest.stock_daily_metric m on m.source='daoshare' and m.ts_code=d.ts_code and m.trade_date=d.trade_date
 and m.trade_date >= $1::date and m.trade_date < $1::date+interval '1 month'
 left join market_ingest.stock_trade_direction td on td.source='daoshare' and td.ts_code=d.ts_code and td.trade_date=d.trade_date
 and td.trade_date >= $1::date and td.trade_date < $1::date+interval '1 month'
 left join market_ingest.money_flow f on f.source='daoshare' and f.scope='moneyflow_dc' and f.code=d.ts_code and f.trade_date=d.trade_date
 and f.trade_date >= $1::date and f.trade_date < $1::date+interval '1 month'
 left join market_ingest.money_flow mkt on mkt.source='daoshare' and mkt.scope='moneyflow_mkt_dc' and mkt.code='' and mkt.trade_date=d.trade_date
 and mkt.trade_date >= $1::date and mkt.trade_date < $1::date+interval '1 month'
 left join market_ingest.money_flow s on s.source='daoshare' and s.scope='moneyflow_ind_dc' and s.code=i.sector and s.trade_date=d.trade_date
 and s.trade_date >= $1::date and s.trade_date < $1::date+interval '1 month'
), packed as (
 select ts_code,jsonb_agg(jsonb_strip_nulls(to_jsonb(p)-'ts_code') order by trade_date) data
 from points p group by ts_code
), written as (
 insert into market_ingest.chart_month(source,month,symbol,batch,points,checksum)
 select 'daoshare',$1::date,ts_code,$2,data,md5(data::text) from packed
 returning symbol,points,checksum
)
select (select count(*) from days where trade_date in (
 select trade_date from market_ingest.daily_revision where source='daoshare' and dataset='daily'
 and trade_date >= $1::date and trade_date < $1::date+interval '1 month')),coalesce(sum(jsonb_array_length(points)),0),coalesce(md5(string_agg(checksum,'' order by symbol)),'') from written
