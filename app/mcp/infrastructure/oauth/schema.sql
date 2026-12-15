CREATE SCHEMA IF NOT EXISTS mcp;
CREATE TABLE IF NOT EXISTS mcp.clients (
 client_id text PRIMARY KEY, callback text NOT NULL
);
CREATE TABLE IF NOT EXISTS mcp.grants (
 id uuid PRIMARY KEY, owner_id bigint NOT NULL CHECK(owner_id>0),
 client_id text NOT NULL REFERENCES mcp.clients, resource text NOT NULL,
 scopes text[] NOT NULL, expires_at timestamptz NOT NULL, revoked_at timestamptz
);
CREATE INDEX IF NOT EXISTS grants_owner ON mcp.grants(owner_id,expires_at);
CREATE TABLE IF NOT EXISTS mcp.codes (
 digest bytea PRIMARY KEY, grant_id uuid NOT NULL REFERENCES mcp.grants,
 callback text NOT NULL, challenge text NOT NULL, expires_at timestamptz NOT NULL,
 used_at timestamptz
);
CREATE TABLE IF NOT EXISTS mcp.tokens (
 digest bytea PRIMARY KEY, grant_id uuid NOT NULL REFERENCES mcp.grants,
 kind text NOT NULL CHECK(kind IN ('access','refresh')),
 expires_at timestamptz NOT NULL, used_at timestamptz
);
CREATE INDEX IF NOT EXISTS tokens_grant ON mcp.tokens(grant_id);
CREATE TABLE IF NOT EXISTS mcp.oauth_transactions (
 id uuid PRIMARY KEY, client_id text NOT NULL REFERENCES mcp.clients, callback text NOT NULL,
 state text NOT NULL, resource text NOT NULL, challenge text NOT NULL, scopes text[] NOT NULL,
 owner_id bigint, decided_at timestamptz, expires_at timestamptz NOT NULL
);
CREATE TABLE IF NOT EXISTS mcp.authorization_limits (
 grant_id uuid PRIMARY KEY REFERENCES mcp.grants, task_limit integer NOT NULL CHECK(task_limit>=0)
);

CREATE TABLE IF NOT EXISTS mcp.audit_events (
 seq bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 request_id uuid UNIQUE NOT NULL, owner_id bigint NOT NULL, client_id text NOT NULL,
 resource text NOT NULL, action text NOT NULL, outcome text NOT NULL,
 usage_delta integer NOT NULL DEFAULT 0, occurred_at timestamptz NOT NULL DEFAULT clock_timestamp()
);
CREATE INDEX IF NOT EXISTS audit_by_owner ON mcp.audit_events(owner_id,resource,seq DESC);
CREATE INDEX IF NOT EXISTS audit_rate ON mcp.audit_events(owner_id,occurred_at DESC);
-- Consent and revocation must never commit without the corresponding receipt.
CREATE OR REPLACE FUNCTION mcp.record_grant() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 INSERT INTO mcp.audit_events(request_id,owner_id,client_id,resource,action,outcome)
 VALUES(gen_random_uuid(),NEW.owner_id,NEW.client_id,NEW.resource,
 CASE WHEN TG_OP='INSERT' THEN 'grant.create' ELSE 'grant.revoke' END,'ok');
 RETURN NEW;
END $$;
CREATE OR REPLACE TRIGGER grant_created AFTER INSERT ON mcp.grants
 FOR EACH ROW EXECUTE FUNCTION mcp.record_grant();
CREATE OR REPLACE TRIGGER grant_revoked AFTER UPDATE OF revoked_at ON mcp.grants
 FOR EACH ROW WHEN (OLD.revoked_at IS NULL AND NEW.revoked_at IS NOT NULL)
 EXECUTE FUNCTION mcp.record_grant();
