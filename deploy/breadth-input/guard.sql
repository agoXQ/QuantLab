create or replace view breadth_feed.live_factor as
 select d.revision_id,d.object_code,jsonb_build_object('adj_factor',d.payload->'adj_factor') payload
 from market_ingest.daily_revision_row d join market_ingest.daily_revision r on d.revision_id=r.id
 where r.source='daoshare' and r.dataset='adj_factor' and r.trade_date between '2025-04-24' and '2026-12-11';
-- Fail closed on overlapping published observations. Keep no live write privileges.
create or replace function breadth_feed.conflict() returns text
language plpgsql stable security invoker set search_path=pg_catalog as $$
declare pair record; matched bigint;
begin
 if not exists(select from breadth_input.seal where digest='ef275f3ee4fb38c195a950115af0c6dd808221284141c4d093668babe9cc64d9') then return 'unknown bundle'; end if;
 if exists(select from market_ingest.session m join breadth_input.session h using(source,trade_date)
 where m.is_open<>h.is_open and m.trade_date>='2025-04-24') then return 'calendar'; end if;
 if exists(select from market_ingest.daily_price m
 join breadth_input.batch b using(source,trade_date,dataset)
 left join breadth_input.daily_price h using(source,trade_date,dataset,ts_code)
 where (m.dataset='daily' or (m.dataset='index_daily' and m.ts_code in ('000001.SH','000300.SH','000905.SH','000852.SH')))
 and m.close is distinct from h.close and not (m.dataset='daily' and h.ts_code is null and coalesce(m.vol=0 and m.amount=0,false)
 and exists(select from breadth_input.corrections c where c.day=m.trade_date and c.code=m.ts_code and c.action='zero turnover halt' and m.close=c.value::numeric))) then return 'close price';end if;
 if exists(select from market_ingest.daily_revision r where r.source='daoshare' and r.trade_date between '2025-04-24' and '2026-12-11'
 and r.dataset in ('stock_basic','index_weight','bak_basic')) then return 'new historical revision requires reconciliation';end if;
 -- Keep the sealed rows authoritative. Compare one indexed day at a time.
 -- Only the v1 factor projection is consumed, not the original JSON encoding.
 for pair in
   select r.id live_id, h.id sealed_id, r.row_count n,
          r.withdrawn or h.withdrawn or r.field_version<>1 or h.field_version<>1
          or r.row_count<>h.row_count or r.row_count=0 as invalid,
          count(*) over (partition by r.trade_date) versions
   from market_ingest.daily_revision r
   left join breadth_input.daily_revision h using(source,dataset,trade_date)
   where r.source='daoshare' and r.dataset='adj_factor'
     and r.trade_date between '2025-04-24' and '2026-12-11'
 loop
   if pair.sealed_id is null or pair.invalid or pair.versions<>1 then
     return 'new historical revision requires reconciliation';
   end if;
   with factors as (
     select object_code code,payload->>'adj_factor' val, true live
       from breadth_feed.live_factor where revision_id=pair.live_id
     union all
     select object_code,payload->>'adj_factor',false
       from breadth_input.daily_revision_row where revision_id=pair.sealed_id
   ), per_code as (
     select code, count(*) n, count(*) filter(where live) copies,
       min(v) lo, max(v) hi, count(v) valid
     from (select code,live,case when length(val)<=128 and val ~ '^[0-9]+([.][0-9]+)?$'
                       then val::numeric end v from factors) x
     group by code
   )
   select case when bool_and(code<>'' and n=2 and copies=1 and valid=2 and lo=hi and lo>0)
               then count(*) else 0 end into matched from per_code;
   if matched<>pair.n then return 'new historical revision requires reconciliation'; end if;
 end loop;
 if exists(select from market_ingest.stock_suspension s join breadth_input.batch b using(source,trade_date)
 where b.dataset='suspend_d' and not exists(select from breadth_input.stock_suspension h
 where (h.trade_date,h.ts_code,h.suspend_type,h.suspend_timing)=(s.trade_date,s.ts_code,s.suspend_type,s.suspend_timing))
 and not exists(select from breadth_input.corrections c where c.day=s.trade_date and
 ((c.code=s.ts_code and c.action='confirmed halt' and s.suspend_type='S' and s.suspend_timing=c.value)
 or (c.code=s.ts_code and c.action='traded resumption' and s.suspend_type='S' and s.suspend_timing='')
 or (c.code=s.ts_code and c.action='mapped' and exists(select from breadth_input.stock_suspension h where h.trade_date=c.day and h.ts_code=c.value and h.suspend_type=s.suspend_type and h.suspend_timing=s.suspend_timing))))) then return 'suspension';end if;
 if exists(select from market_ingest.sector_member m join breadth_input.sector_daily h using(source,trade_date,ts_code)
 left join breadth_input.sector_member p using(source,trade_date,ts_code,con_code) where p.con_code is null) then return 'industry';end if;
 return '';
end$$;
