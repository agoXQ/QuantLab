\set ON_ERROR_STOP on
SET lock_timeout='2s';
SET statement_timeout='35min';
SET wal_compression=on;
SET max_parallel_workers_per_gather=0;
\if :reverse
\set dest pg_default
\set src ql_market
\else
\set dest ql_market
\set src pg_default
\endif
SELECT current_database() IN ('quantlab_market_data','ql_disk_lab') AND
 pg_tablespace_location(oid)='/ql-market/space' AND NOT pg_is_in_recovery()
 AS permitted FROM pg_tablespace WHERE spcname='ql_market' \gset
\if :permitted
\else
 SELECT 1/0;
\endif
BEGIN;
LOCK TABLE market_ingest.daily_revision_row IN ACCESS EXCLUSIVE MODE NOWAIT;
CREATE TEMP TABLE objects ON COMMIT DROP AS
SELECT c.oid,c.relname,c.relpages FROM pg_class c
 WHERE (c.oid='market_ingest.daily_revision_row'::regclass OR c.oid IN
 (SELECT indexrelid FROM pg_index WHERE indrelid='market_ingest.daily_revision_row'::regclass AND indisvalid AND indisready));
SELECT 1/((count(*)=4 AND bool_and(coalesce(t.spcname,'pg_default')=:'src'))::int)
 FROM objects o JOIN pg_class c ON c.oid=o.oid LEFT JOIN pg_tablespace t ON t.oid=c.reltablespace;
CREATE TEMP TABLE witness ON COMMIT DROP AS
 SELECT count(*) n,sum(hashtextextended(r::text,42)::numeric) digest
 FROM market_ingest.daily_revision_row r;
TABLE witness;
ALTER INDEX market_ingest.daily_revision_row_pkey SET TABLESPACE :dest;
ALTER INDEX market_ingest.idx_daily_revision_row_object SET TABLESPACE :dest;
ALTER INDEX market_ingest.idx_daily_revision_row_code SET TABLESPACE :dest;
ALTER TABLE market_ingest.daily_revision_row SET TABLESPACE :dest;
SELECT 1/((count(*)=4 AND bool_and(coalesce(t.spcname,'pg_default')=:'dest'))::int)
 FROM objects o JOIN pg_class c ON c.oid=o.oid LEFT JOIN pg_tablespace t ON t.oid=c.reltablespace;
SELECT 1/((w.n=s.n AND w.digest=s.digest)::int) FROM witness w CROSS JOIN
 (SELECT count(*) n,sum(hashtextextended(r::text,42)::numeric) digest
 FROM market_ingest.daily_revision_row r) s;
COMMIT;
CHECKPOINT;
