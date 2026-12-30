-- SELECT template for a read-only transaction. Prefix with
-- WITH g(code,d,symbol) AS (VALUES ...), dates typed as date.
-- Use bounded groups and COPY output to isolated facts or legacy.
select g.code,g.d,b.open_price,b.high_price,b.low_price,b.close_price,b.volume,b.amount,b.created_at,
u.verdict,u.trading,u.collected_at,u.bar,
dr.id,dr.visible_at,dr.revision_scope,dr.withdrawn,do1.payload->>'open',do1.payload->>'high',do1.payload->>'low',do1.payload->>'close',do1.payload->>'vol',do1.payload->>'amount',
sr.id,sr.visible_at,sr.revision_scope,sr.withdrawn,sus.stops,sus.misc,
v.exchange,v.listing_date,v.delisting_date
from g
left join lateral(select * from market_bar where stock_code=g.code and trade_date=g.d and period='day' and data_version='tushare-daily-raw-v1' limit 2)b on true
left join lateral(select verdict,trading,collected_at,bar from bao_history_v1.observation where symbol=lower(right(g.symbol,2))||'.'||g.code and trade_date=g.d and not is_index order by id desc limit 1)u on true
left join lateral(select id,visible_at,revision_scope,withdrawn from market_ingest.daily_revision where source='daoshare' and dataset='daily' and trade_date=g.d order by visible_at desc,id desc limit 1) dr on true
left join lateral(select payload from market_ingest.daily_revision_row where revision_id=dr.id and object_code=g.symbol limit 2) do1 on true
left join lateral(select id,visible_at,revision_scope,withdrawn from market_ingest.daily_revision where source='daoshare' and dataset='suspend_d' and trade_date=g.d order by visible_at desc,id desc limit 1) sr on true
left join lateral(select count(*)filter(where payload->>'suspend_type'='S' and coalesce(payload->>'suspend_timing','')='') stops,count(*) filter(where not (payload->>'suspend_type'='S' and coalesce(payload->>'suspend_timing','')='')) misc from market_ingest.daily_revision_row where revision_id=sr.id and object_code=g.symbol)sus on true
left join lateral(select exchange,listing_date,delisting_date from security where stock_code=g.code and asset_type='STOCK' limit 2)v on true;
