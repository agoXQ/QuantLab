CREATE TABLE IF NOT EXISTS strategy_command_receipt (
 command_id uuid PRIMARY KEY, owner_id bigint NOT NULL, fingerprint bytea NOT NULL,
 strategy_id bigint NOT NULL, version_id bigint NOT NULL, reason text NOT NULL, created_at timestamptz DEFAULT now()
);
CREATE TABLE IF NOT EXISTS strategy_version_source (
 version_id bigint PRIMARY KEY, command_id uuid UNIQUE NOT NULL, mode text NOT NULL,
 source_strategy_id bigint, source_version_id bigint, digest text NOT NULL
);
CREATE TABLE IF NOT EXISTS strategy_event_outbox (
 event_id uuid PRIMARY KEY, strategy_id bigint NOT NULL, version_id bigint UNIQUE NOT NULL,
 kind text NOT NULL, created_at timestamptz DEFAULT now(), delivered_at timestamptz
);
