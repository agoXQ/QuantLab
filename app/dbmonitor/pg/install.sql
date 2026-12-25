BEGIN;
CREATE OR REPLACE FUNCTION public.ql_events(bigint) RETURNS SETOF text
AS '$libdir/monitor','ql_events' LANGUAGE C VOLATILE STRICT PARALLEL UNSAFE;
REVOKE ALL ON FUNCTION public.ql_events(bigint) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION public.ql_events(bigint) TO ql_monitor;
COMMIT;
