create schema if not exists breadth;
create table if not exists breadth.current(id boolean primary key check(id),version text not null,as_of date not null);
create table if not exists breadth.calendar(version text,day date,ready boolean,primary key(version,day));
create table if not exists breadth.member(version text,day date,kind text,pool text,code text,primary key(version,kind,pool,day,code));
create table if not exists breadth.benchmark(version text,day date,code text,price numeric,primary key(version,day,code));
create table if not exists breadth.total(version text,day date,j int,n int,above int,hi int,lo int,halt int,short int,gap int,factor int,primary key(version,day,j));
create table if not exists breadth.feature(version text,day date,code text,name text,price numeric,flags smallint[],refs text[],primary key(version,day,code));
create table if not exists breadth.index_basis(version text,day date,pool text,source_day date,revision bigint,hash text,reason text,primary key(version,day,pool));
create table if not exists breadth.history_master(
 day date primary key, revision bigint not null, source_hash text not null,
 hash text not null, stocks jsonb not null check(jsonb_array_length(stocks)>0),
 verified_at timestamptz not null default clock_timestamp());
create table if not exists breadth.request_count(plan text primary key, calls integer not null);
create table if not exists breadth.issuance_evidence(
 day date not null, code text not null, source_ref text not null check (btrim(source_ref)<>''),
 primary key(day,code));
alter table breadth.history_master add column if not exists issuance_hash text not null default '';
