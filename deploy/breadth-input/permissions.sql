-- Run as migration owner. Roles are provisioned separately without ownership
-- or inherited market write permissions. The service needs two connections.
begin;
grant usage on schema breadth,breadth_feed to :"reader", :"runner";
grant select on breadth.current,breadth.calendar,breadth.feature,breadth.total,breadth.member,breadth.benchmark,breadth.index_basis to :"reader", :"runner";
grant select on breadth_feed.batch,breadth_feed.daily_revision,breadth_feed.sector_daily,breadth_feed.sector_label to :"reader";
grant usage on schema breadth_input,market_ingest to :"runner";
grant select on all tables in schema breadth_feed,breadth_input to :"runner";
grant select on market_ingest.session,market_ingest.daily_price,market_ingest.daily_revision,market_ingest.stock_suspension,market_ingest.sector_member to :"runner";
grant select on breadth.issuance_evidence,breadth.history_master to :"runner";
grant insert,update on breadth.history_master to :"runner";
grant insert,update,delete on breadth.current,breadth.calendar,breadth.feature,breadth.total,breadth.member,breadth.benchmark,breadth.index_basis to :"runner";
commit;
