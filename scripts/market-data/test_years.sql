create schema market_ingest;
create schema bao_history_v1;
create table market_ingest.daily_revision(id bigint);
create table market_ingest.daily_revision_row(id bigint);
create table bao_history_v1.listings(symbol text,ipo date);
create table bao_history_v1.hs300_pair(id int);
create table bao_history_v1.observation(id int);
create table public.market_bar(id int);
create table public.trading_calendar(trade_date date,is_open boolean);
create table public.security(stock_code text, exchange text, asset_type text,listing_date date,delisting_date date);
insert into public.security values ('600000','SSE','STOCK',null,'2021-04-01'),('600001','SSE','STOCK',null,null);
insert into bao_history_v1.listings values('sh.600000','2021-02-01');
\i years.sql
do $$
begin
if (select count(*) from research_years.members('2021-01-01'))<>0 or
 (select count(*) from research_years.members('2021-02-01'))<>1 or
 (select count(*) from research_years.members('2021-04-01'))<>0 then
 raise exception 'membership boundary';end if;
end$$;
begin;
insert into market_bar values (1);
rollback;
do $$begin if exists(select from research_years.changes) then raise exception 'rollback';end if; end$$;
insert into public.market_bar values (2);
update market_ingest.daily_revision set id=3;
truncate bao_history_v1.listings;
do $$begin if (select count(*) from research_years.changes)<>3 then raise exception 'stale cache';end if; end$$;
