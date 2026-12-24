-- Synthetic 240-session comparison. Requires an empty disposable database.
begin;
do $$ begin if current_database()<>'breadth_test' or exists(select from market_ingest.daily_revision) then raise exception 'fresh fixture database required'; end if; end $$;
set local search_path=market_ingest,public;
create temp table sessions as select date '2025-12-29'+i d from generate_series(0,238) i union all select date '2026-12-24';
create temp table symbols as select i,case i when 1 then '688017.SH' when 2 then '000001.SZ' when 3 then '920001.BJ' else (600000+i)::text||'.SH' end code from generate_series(1,5000) i;
insert into daily_price(source,dataset,trade_date,ts_code,close) select 'daoshare','daily',d,code,10 from sessions cross join symbols;
insert into stock_daily_metric(source,trade_date,ts_code,pb) select 'daoshare',d,code,2 from sessions cross join symbols;
insert into stock_trade_direction select 'daoshare',d,code,10,20 from sessions cross join symbols;
insert into money_flow(source,scope,trade_date,code,large_net) select 'daoshare','moneyflow_dc',d,code,4 from sessions cross join symbols;
insert into money_flow(source,scope,trade_date,code,net_amount_rate) select 'daoshare','moneyflow_ind_dc',d,'BK',8 from sessions;
insert into sector_label select 'daoshare',d,'BK','fixture','行业板块',1,2 from sessions;
insert into sector_member select 'daoshare',d,'BK',code,'fixture' from sessions cross join symbols;
insert into daily_revision(source,dataset,trade_date,field_version,visible_at,row_count,fingerprint)
select 'daoshare',ds,d,1,now(),5000,'fixture' from sessions cross join unnest(array['cyq_perf','margin_detail']) ds;
insert into daily_revision_row select id,i,code,case dataset when 'cyq_perf' then '{"winner_rate":42}'::jsonb else '{"rzmre":50,"rzche":20}'::jsonb end from daily_revision cross join symbols;
commit;
analyze;
