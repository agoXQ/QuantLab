-- Run in a transaction as the restricted, non-login lookup owner.
-- Keep the ordinary market reader's exact date, source and UTC timestamp format.
create or replace function breadth_feed.reader_frontier(cutoff date)
returns text language sql stable strict security definer
set search_path=pg_catalog set timezone='UTC' set datestyle='ISO, MDY'
as $$
 select md5(concat_ws('/', 'breadth-v4',cutoff,
  (select max(id) from market_ingest.daily_revision where source='daoshare' and trade_date<=cutoff),
  (select max(last_attempt_at) from market_ingest.batch where source='daoshare' and trade_date<=cutoff)))
$$;
revoke all on function breadth_feed.reader_frontier(date) from public;
grant execute on function breadth_feed.reader_frontier(date) to :"runner";
