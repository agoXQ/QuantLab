BEGIN;
CREATE SCHEMA IF NOT EXISTS ql_console;
REVOKE ALL ON SCHEMA ql_console FROM PUBLIC;
CREATE TABLE IF NOT EXISTS ql_console.policy_epoch(
 revision bigint PRIMARY KEY CHECK(revision > 0), policy text NOT NULL
);
CREATE TABLE IF NOT EXISTS ql_console.workspace(
 session_hash text PRIMARY KEY, actor text NOT NULL, token_hash text NOT NULL, policy text NOT NULL,
 expires_at timestamptz NOT NULL, revoked_at timestamptz
);
CREATE TABLE IF NOT EXISTS ql_console.intent(
 id uuid PRIMARY KEY, actor text NOT NULL, session_hash text NOT NULL, policy text NOT NULL,
 target text NOT NULL, generation bigint NOT NULL, schema_name text NOT NULL,
 table_name text NOT NULL, relation_oid bigint NOT NULL, action text NOT NULL,
 expected integer NOT NULL CHECK(expected BETWEEN 1 AND 100),
 grants text[] NOT NULL, request_hash text NOT NULL, snapshot_hash text NOT NULL, confirmation_hash text NOT NULL,
 state text NOT NULL CHECK(state IN ('PREVIEWED','CANCELLED','REJECTED','EXPIRED','EXECUTING','UNKNOWN','COMMITTED','NOT_COMMITTED')),
 expires_at timestamptz NOT NULL, accepted_at timestamptz,
 attempts integer NOT NULL DEFAULT 0, next_check timestamptz
);
CREATE UNIQUE INDEX IF NOT EXISTS one_active ON ql_console.intent(target,generation,schema_name,table_name)
 WHERE state IN ('EXECUTING','UNKNOWN');
CREATE INDEX IF NOT EXISTS expiring ON ql_console.intent(expires_at) WHERE state='PREVIEWED';
CREATE TABLE IF NOT EXISTS ql_console.event(
 seq bigserial PRIMARY KEY,id uuid NOT NULL, actor text NOT NULL, target text NOT NULL,
 policy text NOT NULL, schema_name text NOT NULL, table_name text NOT NULL,
 action text NOT NULL, state text NOT NULL, affected integer,
 grants text[] NOT NULL, request_id uuid NOT NULL, elapsed_ms bigint NOT NULL DEFAULT 0,
 created_at timestamptz NOT NULL DEFAULT clock_timestamp()
);
CREATE INDEX IF NOT EXISTS actor_history ON ql_console.event(actor,seq DESC);
CREATE INDEX IF NOT EXISTS operation_history ON ql_console.event(id,seq DESC);
CREATE UNIQUE INDEX IF NOT EXISTS one_terminal ON ql_console.event(id)
 WHERE state IN ('COMMITTED','NOT_COMMITTED','CANCELLED','REJECTED','EXPIRED','SUCCEEDED','DENIED','FAILED','NO_CHANGE');
COMMIT;
