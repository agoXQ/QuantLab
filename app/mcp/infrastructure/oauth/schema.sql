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
