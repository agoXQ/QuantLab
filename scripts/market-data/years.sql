BEGIN;
SET LOCAL lock_timeout='900ms';
SET LOCAL statement_timeout='12s';
CREATE SCHEMA research_years;
CREATE TABLE research_years.changes(tx xid8 PRIMARY KEY);
CREATE UNLOGGED TABLE research_years.proofs(
 k text PRIMARY KEY, generation bigint NOT NULL, body bytea NOT NULL,
 saved timestamptz NOT NULL DEFAULT clock_timestamp());
CREATE FUNCTION research_years.changed() RETURNS trigger
 LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
BEGIN
 INSERT INTO research_years.changes VALUES(pg_current_xact_id()) ON CONFLICT DO NOTHING;
 RETURN NULL;
END $$;
REVOKE ALL ON FUNCTION research_years.changed() FROM PUBLIC;
DO $$
DECLARE rel regclass;
BEGIN
 FOREACH rel IN ARRAY ARRAY['public.security'::regclass,'public.market_bar'::regclass,
 'public.trading_calendar'::regclass,'market_ingest.daily_revision'::regclass,
 'market_ingest.daily_revision_row'::regclass,'bao_history_v1.observation'::regclass,
 'bao_history_v1.listings'::regclass,'bao_history_v1.hs300_pair'::regclass]
 LOOP
 EXECUTE format('CREATE TRIGGER research_refresh AFTER INSERT OR UPDATE OR DELETE OR TRUNCATE ON %s FOR EACH STATEMENT EXECUTE FUNCTION research_years.changed()',rel);
 END LOOP;
END $$;
CREATE FUNCTION research_years.members(d date) RETURNS SETOF text LANGUAGE sql STABLE AS $$
 SELECT s.stock_code::text FROM public.security s LEFT JOIN bao_history_v1.listings l
 ON l.symbol=CASE s.exchange WHEN 'SSE' THEN 'sh.' WHEN 'SZSE' THEN 'sz.' END||s.stock_code
 WHERE s.asset_type='STOCK' AND coalesce(s.listing_date,l.ipo)<=d
 AND (s.delisting_date IS NULL OR d<s.delisting_date)
 AND (s.listing_date IS NULL OR l.ipo IS NULL OR s.listing_date=l.ipo)
 ORDER BY s.stock_code
$$;
COMMIT;
