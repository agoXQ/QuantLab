begin isolation level repeatable read read only;
set local statement_timeout='10s';
copy (with l as (select distinct on (trade_date) trade_date,id,visible_at,withdrawn,revision_scope from market_ingest.daily_revision where source='daoshare' and dataset='trade_cal' and visible_at<=now() and trade_date between '2025-11-01' and '2026-12-31' order by trade_date,visible_at desc,id desc) select l.*,r.payload->>'is_open' from l left join market_ingest.daily_revision_row r on r.revision_id=l.id) to stdout;
rollback;
