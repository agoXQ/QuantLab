-- Disposable PG16 only. Everything including roles rolls back.
begin;
create role lookup_worker;
create role lookup_stranger;
create role lookup_owner;
create schema breadth_feed authorization lookup_owner;
create schema breadth_input;
create schema market_ingest;
create table breadth_input.daily_revision_row(revision_id bigint,ordinal int,object_code text,payload jsonb,primary key(revision_id,ordinal));
create table market_ingest.daily_revision_row(like breadth_input.daily_revision_row including all);
insert into breadth_input.daily_revision_row values(7,1,'old','{}');
insert into market_ingest.daily_revision_row values(7,1,'live','{}'),(8,1,'hidden','{}');
create view breadth_feed.daily_revision as select * from (values(7::bigint,false),(1000000000007,false),(1000000000008,true)) v(id,withdrawn);
grant usage on schema breadth_input,market_ingest to lookup_owner;
grant select on breadth_input.daily_revision_row,market_ingest.daily_revision_row,breadth_feed.daily_revision to lookup_owner;
grant usage on schema breadth_feed to lookup_worker;
set local role lookup_owner;
\set runner lookup_worker
\if :installed
\ir lookup.sql
\endif
set local role lookup_worker;
do $$
begin
 assert to_regprocedure('breadth_feed.revision_rows(bigint)') is not null,'restricted lookup missing';
 assert (select object_code from breadth_feed.revision_rows(7))='old';
 assert (select object_code from breadth_feed.revision_rows(1000000000007) where revision_id=1000000000007)='live';
 assert not exists(select from breadth_feed.revision_rows(1000000000008));
 assert not exists(select from breadth_feed.revision_rows(8));
 assert not has_table_privilege(current_user,(select oid from pg_class where relname='daily_revision_row' limit 1),'SELECT');
end $$;
reset role;
do $$begin
 assert not has_function_privilege('lookup_stranger','breadth_feed.revision_rows(bigint)','execute');
 insert into breadth_input.daily_revision_row values(1000000000007,1,'collision','{}');
 begin
  perform * from breadth_feed.revision_rows(1000000000007);
  raise exception 'collision accepted';
 exception when raise_exception then
  if sqlerrm<>'revision namespace collision' then raise; end if;
 end;
end $$;
drop function breadth_feed.revision_rows(bigint);
rollback;
