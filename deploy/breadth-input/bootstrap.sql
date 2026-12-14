\set ON_ERROR_STOP on
begin;
set local lock_timeout='5s';
set local search_path=pg_catalog;
select set_config('breadth.target', :'target', true);
do $$begin
 if current_database()<>current_setting('breadth.target') or not pg_try_advisory_xact_lock(hashtext('quantlab.breadth.daily')) then
 raise exception 'wrong target or busy'; end if;
end$$;
create schema if not exists breadth_input;
create table if not exists breadth_input.seal(id boolean primary key check(id),digest text not null);
select exists(select from breadth_input.seal) as installed \gset
\if :installed
select exists(select from breadth_input.seal where digest=:'digest') as identical \gset
\if :identical
commit;
\quit
\else
do $$begin raise exception 'another bundle installed';end$$;
\endif
\endif
create schema breadth_feed;
create table breadth_input.roster(day date primary key, body jsonb not null);
create table breadth_input.corrections(day date,code text,action text,value text,reference text);
create table breadth_input.evidence(like breadth.issuance_evidence including all);
do $$
declare t text;
begin
 foreach t in array array['session','daily_price','batch','sector_daily','sector_label','sector_member','stock_suspension','daily_revision','daily_revision_row'] loop
 execute format('create table breadth_input.%I (like market_ingest.%I including all)',t,t);
 if t not in ('daily_revision_row','daily_revision') then
 execute format('create view breadth_feed.%I as select * from breadth_input.%I union all select * from market_ingest.%I where trade_date > date ''2026-12-11''',t,t,t);
 end if;
 end loop;
end$$;
-- Private IDs are generated here. Map live IDs into a separate positive range.
create or replace view breadth_feed.daily_revision as
 select id,source,dataset,trade_date,field_version,visible_at,observed_at,row_count,fingerprint,withdrawn from breadth_input.daily_revision where dataset<>'stock_basic'
 union all select id+1000000000000,source,dataset,trade_date,field_version,visible_at,observed_at,row_count,fingerprint,withdrawn from market_ingest.daily_revision
 where trade_date>'2026-12-11';
create view breadth_feed.daily_revision_row as
 select revision_id,ordinal,object_code,payload from breadth_input.daily_revision_row
 union all select revision_id+1000000000000,ordinal,object_code,payload from market_ingest.daily_revision_row;
set local search_path=breadth_input,pg_catalog;
create temporary table tmp(i int,c text,p jsonb) on commit drop;
