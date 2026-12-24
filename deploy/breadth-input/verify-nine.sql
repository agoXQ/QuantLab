-- Read-only, fixed incident dates. Run with ON_ERROR_STOP.
begin isolation level repeatable read read only;
do $$
declare d date; v text; features integer;
begin
 select version into v from breadth.current where id and as_of>='2026-12-24';
 if v is null then raise exception 'publication behind 2026-12-24'; end if;
 if v like '%-daily-v4' then v:='breadth-daily-v4'; end if;
 for d in select date '2026-12-14'+i from generate_series(0,10)i where i not in (5,6) loop
  select count(*) into features from breadth.feature where day=d and version=v;
  if features=0 or not exists(select from breadth.calendar where day=d and version=v and ready)
   or (select count(*) from breadth.benchmark where day=d and version=v and price>0 and code in ('000001.SH','000300.SH','000905.SH','000852.SH'))<>4
   or not exists(select from breadth.member where day=d and version=v and kind='industry')
   or (select count(*) from breadth.total t where t.day=d and t.version=v and t.j between 1 and 4 and t.gap=0 and t.factor=0
      and t.n+t.short+t.halt=features and t.n>0)<>4
  then raise exception 'incomplete breadth %',d; end if;
  if exists(
    select from (
      select j,count(*) filter(where x>=0) eligible,
        count(*) filter(where x>=0 and (x&1)>0) up,
        count(*) filter(where x>=0 and (x&2)>0) highs,
        count(*) filter(where x>=0 and (x&4)>0) lows,
        count(*) filter(where x=-1) halted,count(*) filter(where x=-2) too_short
      from breadth.feature cross join lateral unnest(flags) with ordinality a(x,j)
      where day=d and version=v group by j
    ) r full join (select * from breadth.total where day=d and version=v) t using(j)
    where r.j is null or t.j is null or
      (r.eligible,r.up,r.highs,r.lows,r.halted,r.too_short) is distinct from (t.n,t.above,t.hi,t.lo,t.halt,t.short)
  ) then raise exception 'feature and total mismatch %',d; end if;
  raise notice 'verified % features=%',d,features;
 end loop;
end $$;
commit;
