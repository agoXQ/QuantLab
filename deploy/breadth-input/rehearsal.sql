-- Synthetic data ONLY. Fresh disposable PG16 database after market_ingest/schema.sql
-- and daily.sql. psql variables stocks (<=5999), ballast (up to 82306704).
\set ON_ERROR_STOP on
do $$begin
 if current_database()<>'breadth_rehearsal' or exists(select from market_ingest.daily_revision)
 or exists(select from breadth.current) then raise exception 'fresh rehearsal DB required'; end if;
end$$;
create schema breadth_feed;
create schema breadth_input;
create role rehearsal_worker;
create role rehearsal_owner;
create unlogged table breadth_input.daily_revision_row(like market_ingest.daily_revision_row including indexes);
create table breadth_input.daily_revision(like market_ingest.daily_revision including indexes);
-- No FK or data changes on the application table. Fill a private synthetic relation.
alter table market_ingest.daily_revision_row rename to empty_detail;
create unlogged table market_ingest.daily_revision_row(like market_ingest.empty_detail);
insert into market_ingest.daily_revision_row
 select 1000000+i/10000,i%10000,'000001.SZ','{"padding":"XXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXX"}'::jsonb
 from generate_series(1,:ballast) i;
set maintenance_work_mem='384MB';
alter table market_ingest.daily_revision_row add primary key(revision_id,ordinal);
create index on market_ingest.daily_revision_row(revision_id,object_code);
-- SEED
insert into market_ingest.session
 select 'daoshare',date '2026-12-24'-i,extract(isodow from date '2026-12-24'-i)<=5 from generate_series(0,450)i;
create temp table days as select trade_date d,row_number() over(order by trade_date) i from market_ingest.session where is_open;
create temp table symbols as select j,lpad(j::text,6,'0')||'.SZ' code from generate_series(1,:stocks) j;
insert into market_ingest.batch(source,dataset,trade_date,status,row_count)
 select 'daoshare',k,d,'complete',n from days cross join (values('daily',:stocks),('index_daily',6),('suspend_d',0),('adj_factor',:stocks),('stock_basic',:stocks),('dc_member',:stocks)) v(k,n);
insert into market_ingest.daily_price(source,dataset,trade_date,ts_code,close)
 select 'daoshare','daily',d,code,10+i from days cross join symbols;
insert into market_ingest.daily_price(source,dataset,trade_date,ts_code,close)
 select 'daoshare','index_daily',d,k,3500+i from days cross join (values('000001.SH'),('000300.SH'),('000905.SH'),('000852.SH'),('399001.SZ'),('399006.SZ')) v(k);
insert into market_ingest.sector_daily(source,trade_date,ts_code,category)
 select 'daoshare',d,'BK001','行业板块' from days where i>240;
insert into market_ingest.sector_member select 'daoshare',d,'BK001',code,'A' from days cross join symbols where i>240;
insert into market_ingest.daily_revision(source,dataset,trade_date,field_version,visible_at,row_count,fingerprint)
 select 'daoshare',k,d,1,now(),:stocks,'synthetic' from days cross join (values('adj_factor'),('stock_basic')) v(k);
insert into breadth_input.daily_revision select * from market_ingest.daily_revision where trade_date<='2026-12-11';
create temp view details as select id,j,code,case when dataset='adj_factor' then '{"adj_factor":"1"}'::jsonb
 else '{"list_status":"L","list_date":"20240301","name":"fixture"}'::jsonb end payload,trade_date
 from market_ingest.daily_revision cross join symbols;
insert into breadth_input.daily_revision_row select id,j,code,payload from details where trade_date<='2026-12-11';
insert into market_ingest.daily_revision_row select id,j,code,payload from details where trade_date>'2026-12-11';
create view breadth_feed.daily_revision as
 select id,source,dataset,trade_date,row_count,withdrawn,fingerprint from breadth_input.daily_revision
 union all select id+1000000000000,source,dataset,trade_date,row_count,withdrawn,fingerprint from market_ingest.daily_revision where trade_date>'2026-12-11';
do $$declare t text; begin
 foreach t in array array['session','batch','daily_price','stock_suspension','sector_daily','sector_member','sector_label'] loop
 execute format('create view breadth_feed.%I as select * from market_ingest.%I',t,t);
 end loop;
end$$;
-- No overlapping live history in this synthetic input. Real conflict() is tested separately.
create function breadth_feed.conflict() returns text language sql as $$select ''::text$$;
grant usage on schema breadth_feed,breadth_input to rehearsal_worker,rehearsal_owner;
grant create on schema breadth_feed to rehearsal_owner;
grant usage on schema market_ingest to rehearsal_owner;
grant select on market_ingest.batch,market_ingest.daily_revision,market_ingest.daily_revision_row,breadth_input.daily_revision_row,breadth_feed.daily_revision to rehearsal_owner;
grant select on all tables in schema breadth_feed,breadth_input to rehearsal_worker;
grant usage on schema breadth to rehearsal_worker;
grant select,insert,update,delete on all tables in schema breadth to rehearsal_worker;
begin;
set local role rehearsal_owner;
\set runner rehearsal_worker
\ir lookup.sql
\ir reader-frontier.sql
commit;
analyze;
