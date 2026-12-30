-- PostgreSQL read-only inventory. Zero timely revisions is conclusive.
-- Non-zero is an upper bound, not proof of eligibility.
with cut as (
 select dataset,trade_date,revision_scope,withdrawn,
 case when dataset in ('index_daily','index_daily_major')
 then visible_at <= (trade_date+time '15:00') at time zone 'Asia/Shanghai'
 else visible_at < (trade_date+1)::timestamp at time zone 'Asia/Shanghai' end timely
 from market_ingest.daily_revision where source='daoshare'
)
select dataset,count(*),count(distinct trade_date),
 count(distinct trade_date) filter(where timely and not withdrawn and revision_scope='full')
from cut where dataset in ('tdx_index','tdx_member','tdx_daily','index_weight',
 'index_daily','index_daily_major','dividend') group by 1 order by 1;

select count(*) events,
 count(*) filter(where (payload->>'imp_ann_date' is not null
  and payload->>'div_proc'='实施'
  and payload->>'ex_date'=to_char(trade_date,'YYYYMMDD')) is true) dated,
 count(*) filter(where payload ? 'published_at') stamped,
 count(*) filter(where trade_date=date '2025-07-03') sample_batch,
 count(*) filter(where trade_date=date '2025-07-03' and object_code='000617.SZ'
  and payload->>'imp_ann_date'='2025-06-25' and payload->>'record_date'='2025-07-02'
  and (payload->>'cash_per_share')::numeric=0.057
  and (payload->>'stock_per_share')::numeric=0) matched
from market_ingest.daily_revision r join market_ingest.daily_revision_row o on o.revision_id=r.id
where dataset='dividend' and source='daoshare' and not withdrawn;
