-- Offline diagnostics only. Require a transaction, no permanent writes.
-- facts and legacy contain the latest revision (including withdrawals).
-- historic is verified against the original archive digest before COPY.
-- aliases maps BSE legacy codes to 920 codes, only for pre-switch joins.
create temp view gap_evidence as
select p.code,p.d,
 case
 when f.v is not null or f.c is not null or f.dc is not null or f.dvol is not null
   or f.trading or b.active<>0 or b.v<>0 or b.a<>0 or l.trading or l.dc is not null
   or l.v is not null or f.sw or f.dw then null
 when f.ss='full' and not f.sw and f.stops=1 then 'direct'
 when f.sr is null and h.kind='S' and h.timing='' then 'archive'
 when l.ss='full' and not l.sw and l.stops=1 then 'legacy'
 when b.active=0 and b.observed is not null and b.o=b.h and b.h=b.l and b.l=b.c and b.c>0
 then 'inactive'
 end reason,
 f.verdict='CONFLICT' as conflict, f.misc>0 as mixed,
 f.sv < (p.d+1)::timestamp at time zone 'Asia/Shanghai' as timely_direct
from pending p join facts f using(code,d)
left join historic h on h.symbol=p.symbol and h.d=p.d
left join aliases a on p.exchange='BSE' and p.code=a.code and p.d<date '2025-10-09'
left join legacy l on a.old=l.code and p.d=l.d
left join bao b on b.code=p.code and b.d=p.d;

-- Recheck the original 17 in the paired pilot. A collision fails the
-- unique key check. A withheld revision must never resurrect an earlier one.
create temp table pilot_evidence on commit drop as
with rev as (
 select distinct on (dataset,trade_date) id,dataset,trade_date,revision_scope,withdrawn
 from market_ingest.daily_revision
 where source='daoshare' and dataset in ('daily','suspend_d')
 order by dataset,trade_date,visible_at desc,id desc
), paired as (
 select trade_date from rev where not withdrawn and revision_scope='full'
 group by trade_date having count(*)=2
), raw as (
 select g.code,g.d,dataset,payload x
 from gaps g join paired on trade_date=g.d join rev using(trade_date)
 join market_ingest.daily_revision_row on revision_id=rev.id
 and object_code=g.code||case g.exchange when 'SZSE' then '.SZ' when 'SSE' then '.SH' when 'BSE' then '.BJ' end
 where not exists(select from pending p where p.code=g.code and p.d=g.d)
 and (select count(distinct dataset) from market_ingest.batch b where b.source='daoshare'
 and b.dataset in ('daily','suspend_d') and b.trade_date=g.d and status='complete')=2
)
select code,d,case when dataset='daily' then 'candidate' else 'pilot_stop' end reason,
 (x->>'open')::numeric o,(x->>'high')::numeric h,(x->>'low')::numeric l,
 (x->>'close')::numeric c,(x->>'vol')::numeric*100 v,(x->>'amount')::numeric*1000 a
from raw where dataset='daily' or (x->>'suspend_type'='S' and coalesce(x->>'suspend_timing','')='');

-- Keep ALL retrospective evidence separate from executable bars.
create temp view audit_tape as
select code,d,o,h,l,c,v,a,'original' reason from bars
union all select code,d,o,h,l,c,v,a,reason from pilot_evidence
union all select code,d,null,null,null,null,null,null,reason from gap_evidence;
