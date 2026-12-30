-- Eligibility diagnostics only. Do not infer published_at from trade_date.
with headers as (
 select r.id,r.dataset,r.trade_date,r.visible_at,r.observed_at,r.revision_scope,r.withdrawn,r.row_count
 from market_ingest.daily_revision r where source='daoshare' and dataset in
 ('tdx_index','tdx_member','tdx_daily','index_daily','index_daily_major','index_weight','dividend')
), batches as (
 select h.*,x.n,x.stamps,x.versions,
 case when dataset in ('index_daily','index_daily_major') then
 visible_at <= (trade_date+time '15:00') at time zone 'Asia/Shanghai'
 else visible_at < (trade_date+1)::timestamp at time zone 'Asia/Shanghai' end timely
 from headers h cross join lateral (
 select count(*) n,
 count(*) filter(where payload ?| array['published_at','publish_time','release_time','ann_time']) stamps,
 count(*) filter(where payload ?| array['version','revision_id','update_flag','original_version']) versions
 from market_ingest.daily_revision_row where revision_id=h.id
 )x
)
select dataset,count(*),sum(n),sum(stamps),sum(versions),
 count(*) filter(where n<>row_count or withdrawn or revision_scope<>'full'),
 count(*) filter(where visible_at<>observed_at),
 count(*) filter(where timely)
from batches group by dataset order by 1;

-- Separate completeness of each sector directory from its observation time.
with b as (
 select trade_date,object_code,(payload->>'idx_count')::integer expected
 from market_ingest.daily_revision r join market_ingest.daily_revision_row o on r.id=o.revision_id
 where source='daoshare' and dataset='tdx_index' and not withdrawn
), m as (
 select trade_date,object_code,count(distinct payload->>'con_code') constituent_count
 from market_ingest.daily_revision r join market_ingest.daily_revision_row o on r.id=o.revision_id
 where source='daoshare' and dataset='tdx_member' and not withdrawn group by 1,2
)
select count(*),count(*) filter(where expected is distinct from constituent_count),
 count(*) filter(where b.object_code is null) member_only,
 count(distinct m.object_code) filter(where b.object_code is null) member_only_codes,
 count(*) filter(where b.object_code is not null and expected is distinct from constituent_count) mismatch_in_catalog
from b full join m using(trade_date,object_code);
