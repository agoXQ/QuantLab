-- Run against disposable public-market staging only, in the same transaction.
do $$
declare n int;
begin
select count(*) into n from gap_evidence where reason is null;
if n<>0 then raise exception '% unexplained pending keys',n; end if;
if (select count(*) from gap_evidence)<>11004 or
 (select count(distinct (code,d)) from gap_evidence)<>11004 then
 raise exception 'duplicate or missing pending keys'; end if;
end $$;

select reason,count(*),count(*)filter(where conflict),count(*)filter(where mixed),
 count(*)filter(where timely_direct) from gap_evidence group by 1 order by 1;
select reason,count(*) from audit_tape group by 1 order by 1;
do $$
begin
if exists(select from pilot_evidence where reason='candidate' and
 (l>0 and l<=least(o,c) and h>=greatest(o,c) and o is not null and c is not null and v>0 and a>0) is not true)
 or (select count(*) from pilot_evidence where reason='candidate')<>8
 or (select count(*) from pilot_evidence where reason='pilot_stop')<>9
 or exists(select from (select code,d from audit_tape where reason<>'original') e
 full join gaps using(code,d) where e.code is null or gaps.code is null)
 or (select count(*) from bars)<>7480818
 then raise exception 'pilot or coverage mismatch'; end if;
end $$;
savepoint adversarial;
update facts set trading=true where stops=1;
do $$
begin
if (select count(*) from gap_evidence where reason is null)<9427 then
 raise exception 'trade conflict admitted'; end if;
end $$;
rollback to adversarial;

-- Compare reference marks on conflicted dates. Never manufacture a bar.
do $$
declare cash_matches int; mixed_matches int;
begin
 select count(*) filter(where b.c<>bb.c and x.payload->>'div_proc'='实施'
  and x.payload->>'ex_date'=to_char(p.d,'YYYYMMDD')
  and (x.payload->>'stock_per_share')::numeric=0
  and round(b.c-(x.payload->>'cash_per_share')::numeric,2)=bb.c),
 count(*) filter(where b.c=bb.c and f.misc>0)
 into cash_matches,mixed_matches
 from facts f join pending p using(code,d)
 join bars b on b.code=p.code and b.d=p.p
 join bao bb on bb.code=p.code and bb.d=p.d and bb.active=0
 left join market_ingest.daily_revision r on r.dataset='dividend'
  and r.source='daoshare' and r.trade_date=p.d and not r.withdrawn
 left join market_ingest.daily_revision_row x on x.revision_id=r.id and x.object_code=p.symbol
 where f.verdict='CONFLICT';
 if cash_matches<>5 or mixed_matches<>2 or (select count(*) from gap_evidence where conflict)<>7 then
  raise exception 'unexpected status conflicts'; end if;
end $$;
savepoint missing;
delete from aliases;
do $$
begin
 if (select count(*) from gap_evidence where reason is null)<>109 then
  raise exception 'missing identity not quarantined'; end if;
end $$;
rollback to missing;
