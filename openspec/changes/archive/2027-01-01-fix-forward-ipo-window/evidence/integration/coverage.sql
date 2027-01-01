begin isolation level repeatable read read only;
set local statement_timeout='30s';
set local max_parallel_workers_per_gather=0;
copy (select trade_date,is_open from trading_calendar where trade_date between '2025-11-01' and '2026-12-31') to stdout;
\echo ===
copy (select trade_date,is_open from market_ingest.session where source='daoshare' and trade_date between '2025-11-01' and '2027-01-08') to stdout;
\echo ===
copy (select trade_date,is_open from market_ingest.forward_calendar where source='daoshare' and exchange='SSE' and trade_date between '2027-01-01' and '2027-01-08') to stdout;
\echo ===
copy (select trade_date,dataset,status,last_success_at from market_ingest.batch where source='daoshare' and trade_date between '2025-11-01' and '2026-12-31' and dataset in ('daily','suspend_d','stk_limit')) to stdout;
\echo ===
copy (select stock_code,exchange,listing_date,delisting_date from security where asset_type='STOCK') to stdout;
\echo ===
copy (select ts_code,list_date from market_ingest.security_reference where source='daoshare' and dataset='stock_basic') to stdout;
\echo ===
copy (select id, trade_date, visible_at, withdrawn,revision_scope from market_ingest.daily_revision where id=31513 and dataset='stock_basic' and source='daoshare') to stdout;
\echo ===
copy (select object_code,jsonb_build_object('exchange',payload->>'exchange','list_date',payload->>'list_date','delist_date',payload->>'delist_date','list_status',payload->>'list_status') from market_ingest.daily_revision_row where revision_id=31513) to stdout;
\echo ===
copy (select trade_date,ts_code,suspend_type,suspend_timing from market_ingest.stock_suspension where source='daoshare' and trade_date between '2025-11-01' and '2026-12-31') to stdout;
\echo ===
copy (select trade_date,string_agg(ts_code,',' order by ts_code),count(*) filter(where open<=0 or close<=0 or low<=0 or high<low or vol<0 or amount<0) from market_ingest.daily_price where source='daoshare' and dataset='daily' and trade_date between '2025-11-01' and '2026-12-31' group by trade_date) to stdout;
\echo ===
copy (select trade_date,string_agg(stock_code||case when volume=0 then '*' else '' end,',' order by stock_code),count(*) filter(where open_price<=0 or close_price<=0 or low_price<=0 or high_price<low_price or volume<0 or amount<0) from market_bar where period='day' and data_version='tushare-daily-raw-v1' and trade_date between '2025-11-01' and '2026-12-31' group by trade_date) to stdout;
\echo ===
copy (select count(*) from market_bar b join market_ingest.daily_price d on d.trade_date=b.trade_date and b.stock_code=split_part(d.ts_code,'.',1) where b.period='day' and b.data_version='tushare-daily-raw-v1' and b.trade_date='2026-12-31' and d.source='daoshare' and d.dataset='daily' and d.close<>b.close_price) to stdout;
rollback;
