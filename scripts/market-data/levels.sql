\set ON_ERROR_STOP on
BEGIN;
SET LOCAL lock_timeout='2s';
CREATE TABLE replay_pack.levels(revision_id bigint primary key,d date not null,packed text not null) TABLESPACE ql_market;
CREATE TABLE replay_pack.level_events(tx xid8 primary key);
CREATE FUNCTION replay_pack.expire_levels() RETURNS trigger LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
BEGIN
 IF TG_OP='INSERT' THEN
  IF NOT EXISTS(SELECT FROM incoming i JOIN market_ingest.daily_revision r ON r.id=i.revision_id
     WHERE r.source='daoshare' AND r.dataset='stk_limit' AND r.trade_date<='2025-12-31') THEN RETURN NULL;END IF;
 END IF;
 INSERT INTO replay_pack.level_events VALUES(pg_current_xact_id()) ON CONFLICT DO NOTHING;
 RETURN NULL;
END $$;
CREATE TRIGGER levels_append AFTER INSERT ON market_ingest.daily_revision_row REFERENCING NEW TABLE AS incoming FOR EACH STATEMENT EXECUTE FUNCTION replay_pack.expire_levels();
CREATE TRIGGER levels_modify AFTER UPDATE OR DELETE OR TRUNCATE ON market_ingest.daily_revision_row FOR EACH STATEMENT EXECUTE FUNCTION replay_pack.expire_levels();
COMMIT;
BEGIN ISOLATION LEVEL REPEATABLE READ;
SET LOCAL statement_timeout='8min';
SET LOCAL max_parallel_workers_per_gather=0;
INSERT INTO replay_pack.levels
SELECT r.id,r.trade_date, coalesce(d.value,'')
FROM market_ingest.daily_revision r CROSS JOIN LATERAL (
 SELECT string_agg(object_code||'|'||case when payload->>'ts_code'=object_code and payload->>'trade_date'=to_char(r.trade_date,'YYYYMMDD')
 and jsonb_typeof(payload->'up_limit')='number' and jsonb_typeof(payload->'down_limit')='number'
 then (payload->>'up_limit')||'|'||(payload->>'down_limit') else '|' end,';') value
 FROM market_ingest.daily_revision_row WHERE revision_id=r.id and object_code ~ '^[0-9]{6}[.](SH|SZ)$'
) d WHERE source='daoshare' and dataset='stk_limit' and trade_date between '2020-01-01' and '2025-12-31' and not withdrawn and visible_at<=now();
COMMIT;
