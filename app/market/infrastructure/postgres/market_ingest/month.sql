-- Explicit migration; normal market reads do not install or refresh anything.
CREATE TABLE IF NOT EXISTS market_ingest.chart_month (
 source text NOT NULL, month date NOT NULL, symbol text NOT NULL,
 batch bigint NOT NULL, points jsonb NOT NULL, checksum text NOT NULL,
 PRIMARY KEY (source,symbol,month,batch),
 CHECK (jsonb_typeof(points)='array' AND jsonb_array_length(points) BETWEEN 1 AND 31)
);
CREATE INDEX IF NOT EXISTS chart_month_batch ON market_ingest.chart_month(source,month,batch);
CREATE TABLE IF NOT EXISTS market_ingest.chart_manifest (
 source text NOT NULL, month date NOT NULL, batch bigint NOT NULL,
 format_version int NOT NULL, revisions bigint[] NOT NULL,
 point_count bigint NOT NULL, checksum text NOT NULL, published_at timestamptz NOT NULL,
 PRIMARY KEY(source,month)
);
REVOKE ALL ON market_ingest.chart_month, market_ingest.chart_manifest FROM PUBLIC;
DO $roles$
BEGIN
 IF NOT EXISTS (SELECT FROM pg_roles WHERE rolname='ql_chart_reader') THEN
  CREATE ROLE ql_chart_reader NOLOGIN;
 END IF;
 IF NOT EXISTS (SELECT FROM pg_roles WHERE rolname='ql_chart_refresh') THEN
  CREATE ROLE ql_chart_refresh NOLOGIN;
 END IF;
END $roles$;
GRANT USAGE ON SCHEMA market_ingest TO ql_chart_reader,ql_chart_refresh;
GRANT SELECT ON market_ingest.chart_month,market_ingest.chart_manifest,market_ingest.daily_revision TO ql_chart_reader,ql_chart_refresh;
GRANT SELECT ON market_ingest.daily_revision_row,market_ingest.daily_price,market_ingest.stock_daily_metric,
 market_ingest.stock_trade_direction,market_ingest.money_flow,market_ingest.sector_member,market_ingest.sector_label TO ql_chart_refresh;
GRANT INSERT,DELETE ON market_ingest.chart_month TO ql_chart_refresh;
GRANT INSERT,UPDATE ON market_ingest.chart_manifest TO ql_chart_refresh;
