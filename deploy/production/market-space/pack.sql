\set ON_ERROR_STOP on
BEGIN;
SET LOCAL lock_timeout='2s';
CREATE SCHEMA replay_pack;
CREATE TABLE replay_pack.dirty(id xid8 PRIMARY KEY);
CREATE TABLE replay_pack.bars(code text PRIMARY KEY,data text NOT NULL) TABLESPACE ql_market;
CREATE TABLE replay_pack.ready(n bigint NOT NULL);
CREATE FUNCTION replay_pack.expire() RETURNS trigger LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
BEGIN
 IF TG_OP='UPDATE' THEN
   IF NOT EXISTS(SELECT FROM outgoing WHERE period='day' AND data_version='tushare-daily-raw-v1' AND trade_date BETWEEN DATE '2019-10-09' AND DATE '2025-12-31') AND NOT EXISTS(SELECT FROM incoming WHERE period='day' AND data_version='tushare-daily-raw-v1' AND trade_date BETWEEN DATE '2019-10-09' AND DATE '2025-12-31') THEN RETURN NULL;END IF;
 END IF;
 IF TG_OP='DELETE' THEN
   IF NOT EXISTS(SELECT FROM outgoing WHERE period='day' AND data_version='tushare-daily-raw-v1' AND trade_date BETWEEN DATE '2019-10-09' AND DATE '2025-12-31') THEN RETURN NULL;END IF;
 END IF;
 IF TG_OP='INSERT' THEN IF NOT EXISTS(SELECT 1 FROM incoming WHERE period='day' AND data_version='tushare-daily-raw-v1' AND trade_date BETWEEN DATE '2019-10-09' AND DATE '2025-12-31') THEN RETURN NULL;END IF; END IF;
 INSERT INTO replay_pack.dirty VALUES(pg_current_xact_id()) ON CONFLICT DO NOTHING;
 RETURN NULL;
END $$;
CREATE TRIGGER pack_append AFTER INSERT ON public.market_bar REFERENCING NEW TABLE AS incoming FOR EACH STATEMENT EXECUTE FUNCTION replay_pack.expire();
CREATE TRIGGER pack_modify AFTER UPDATE ON public.market_bar REFERENCING OLD TABLE AS outgoing NEW TABLE AS incoming FOR EACH STATEMENT EXECUTE FUNCTION replay_pack.expire();
CREATE TRIGGER pack_remove AFTER DELETE ON public.market_bar REFERENCING OLD TABLE AS outgoing FOR EACH STATEMENT EXECUTE FUNCTION replay_pack.expire();
CREATE TRIGGER pack_clear AFTER TRUNCATE ON public.market_bar FOR EACH STATEMENT EXECUTE FUNCTION replay_pack.expire();
COMMIT;
BEGIN ISOLATION LEVEL REPEATABLE READ;
SET LOCAL statement_timeout='10min';
SET LOCAL max_parallel_workers_per_gather=0;
SET LOCAL work_mem='32MB';
INSERT INTO replay_pack.bars SELECT b.stock_code,coalesce(string_agg((b.trade_date-date '2000-01-01')::text||'|'||
 CASE WHEN (b.open_price>0) IS NOT TRUE THEN 'open'
 WHEN (b.close_price>0) IS NOT TRUE THEN 'close'
 WHEN (b.low_price>0) IS NOT TRUE THEN 'low'
 WHEN (b.high_price>=b.low_price) IS NOT TRUE THEN 'high'
 WHEN (b.volume>=0) IS NOT TRUE THEN 'volume'
 WHEN false AND (b.adj_factor>0) IS NOT TRUE THEN 'adj_factor'
 WHEN true AND b.amount IS NULL THEN 'amount' ELSE '' END||'|'||
 CASE WHEN b.volume=0 THEN '1' ELSE '0' END||
 CASE WHEN b.amount IS NULL THEN '1' ELSE '0' END||
 substr(row(b.open_price,b.high_price,b.low_price,b.close_price,b.volume,b.amount,b.adj_factor)::text,2),';'),'')
 FROM public.market_bar b WHERE b.trade_date BETWEEN DATE '2019-10-09' AND DATE '2025-12-31'
 AND b.period='day' AND b.data_version='tushare-daily-raw-v1' GROUP BY b.stock_code;
INSERT INTO replay_pack.ready SELECT count(*) FROM replay_pack.bars;
COMMIT;
