-- Disposable PostgreSQL only. Start with restored market_ingest, and COPY
-- frozen day bars and STOCK security metadata into bars and sec.
-- Execute the sections below separately in the documented order.
create table bars(code text,d date,o numeric,h numeric,l numeric,c numeric,v bigint,a numeric);create table sec(code text,exchange text,listed date,retired date);
-- After COPY:
create unique index on bars(code,d);
analyze bars;
 create table cal as select d,row_number() over(order by d) n from (select distinct d from bars) t;
create unique index on cal(d);
create table gaps as with spans as(select code,d,lag(d) over(partition by code order by d) p from bars) select s.code,t.d,exchange,s.p,s.d as following from spans s join sec using(code) join cal on cal.d=s.d join cal prev on prev.d=s.p cross join lateral generate_series(prev.n+1,cal.n-1) g join cal t on t.n=g where cal.n>prev.n+1;
select count(*),count(distinct code),count(distinct d) from gaps;

create table pending as with archive as (
select trade_date d,object_code s,count(*)filter(where dataset='daily' and (payload->>'close')::numeric>0 and (payload->>'vol')::numeric>0) prices,
 count(*)filter(where dataset='suspend_d' and payload->>'suspend_type'='S' and coalesce(payload->>'suspend_timing','')='') halts
from market_ingest.daily_revision r join market_ingest.daily_revision_row o on o.revision_id=r.id where source='daoshare' and not withdrawn and dataset in ('daily','suspend_d') and (select count(distinct dataset) from market_ingest.batch b where b.source='daoshare' and b.dataset in ('daily','suspend_d') and b.trade_date=r.trade_date and status='complete')=2 group by 1,2)
select g.*,code||'.'||case exchange when 'SZSE' then 'SZ' when 'SSE' then 'SH' when 'BSE' then 'BJ' end symbol from gaps g left join archive on g.d=archive.d and left(s,6)=code where coalesce(prices+halts,0)<>1;
select exchange,count(*),min(d),max(d),count(*)filter(where code!~'^[0-9]{6}$') from pending group by 1;
create unique index on pending(code,d);
create table facts(code text,d date,o numeric,h numeric,l numeric,c numeric,v bigint,a numeric,created timestamptz,verdict text,trading bool,collected timestamptz,bar jsonb,dr bigint,dv timestamptz,ds text,dw bool,do1 numeric,dh numeric,dl numeric,dc numeric,dvol numeric,da numeric,sr bigint,sv timestamptz,ss text,sw bool,stops int,misc int,exchange text,listed date,retired date,primary key(code,d));
create table legacy(like facts including all);
create table historic(symbol text,d date,kind text,timing text);
create table aliases(old text primary key,code text unique);
create table bao(code text,d date,o numeric,h numeric,l numeric,c numeric,v numeric,a numeric,active int,observed timestamptz,primary key(code,d));
