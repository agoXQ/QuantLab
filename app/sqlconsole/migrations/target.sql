BEGIN;
CREATE SCHEMA IF NOT EXISTS ql_console;
REVOKE ALL ON SCHEMA ql_console FROM PUBLIC;
-- Provision only after independent primary verification, as migration owner.
CREATE TABLE IF NOT EXISTS ql_console.instance(
 singleton boolean PRIMARY KEY DEFAULT true CHECK(singleton),
 target text NOT NULL, generation bigint NOT NULL CHECK(generation>0)
);
CREATE TABLE IF NOT EXISTS ql_console.receipt(
 id uuid PRIMARY KEY, actor text NOT NULL, target text NOT NULL, generation bigint NOT NULL,
 schema_name text NOT NULL, table_name text NOT NULL, relation_oid bigint NOT NULL,
 action text NOT NULL, expected integer NOT NULL CHECK(expected BETWEEN 1 AND 100),
 state text NOT NULL CHECK(state IN ('APPLIED','CLOSED')),
 created_at timestamptz NOT NULL DEFAULT clock_timestamp()
);
COMMIT;
