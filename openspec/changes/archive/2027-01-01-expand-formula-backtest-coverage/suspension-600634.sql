-- Diagnostic copy only. No prices, volume or historical visibility generated.
-- SSE 2021-051 and issuer notice 2021-055. See acceptance-v15.md.
begin;
create view stops53 as
select code,d from stops52
union all
select '600634',trade_date
from trading_calendar
where is_open and trade_date >= date '2020-12-09' and trade_date < date '2021-06-02';
do $$
begin
 if (select count(*) from stops52) <> 18666 or
    (select count(*) from stops53) <> 18781 or
    (select count(distinct (code,d)) from stops53) <> 18781 or
    exists (select from bars where code='600634' and d between '2020-12-09' and '2021-06-01') or
    exists (select from halt45 where code='600634' and d between '2020-12-09' and '2021-06-01' and kind='R') or
    not exists (select from bars where code='600634' and d='2021-06-02' and v>0)
 then raise exception 'suspension panel inconsistent';
 end if;
end $$;
commit;
