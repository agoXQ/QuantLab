-- Example only. For the smoke-test table, the writer has column grants and no DELETE.
-- Run through psql on demo after migrations/target.sql as the provisioning identity.
BEGIN;
-- Provisioner only, after verifying the specific primary and recovery point.
-- No upsert: an existing witness requires manual investigation.
INSERT INTO ql_console.instance(target,generation) VALUES('demo',1);
GRANT USAGE ON SCHEMA ql_console TO sql_rw;
GRANT SELECT ON ql_console.instance TO sql_rw;
GRANT INSERT, SELECT ON ql_console.receipt TO sql_rw;
GRANT USAGE ON SCHEMA public TO sql_ro, sql_rw, sql_locker;
GRANT SELECT(id,note,xmin,ctid) ON public.demo_note TO sql_ro, sql_rw;
GRANT INSERT(id,note), UPDATE(note) ON public.demo_note TO sql_rw;

-- No-login, non-owner role with no members. Only this fixed lock capability
-- is exposed to the execution role. Caller checks pg_locks independently.
GRANT UPDATE ON public.demo_note TO sql_locker;
GRANT USAGE, CREATE ON SCHEMA ql_console TO sql_locker;
SELECT 'lock_' || 'public.demo_note'::regclass::oid AS helper \gset
CREATE FUNCTION ql_console.:"helper"() RETURNS void
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
BEGIN
    LOCK TABLE ONLY public.demo_note IN SHARE ROW EXCLUSIVE MODE NOWAIT;
END;
$$;
REVOKE ALL ON FUNCTION ql_console.:"helper"() FROM PUBLIC;
ALTER FUNCTION ql_console.:"helper"() OWNER TO sql_locker;
REVOKE CREATE ON SCHEMA ql_console FROM sql_locker;
GRANT EXECUTE ON FUNCTION ql_console.:"helper"() TO sql_rw;
COMMIT;
