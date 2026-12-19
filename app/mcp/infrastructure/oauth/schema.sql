CREATE SCHEMA IF NOT EXISTS mcp;
CREATE TABLE IF NOT EXISTS mcp.clients (
 client_id text PRIMARY KEY, callback text NOT NULL
);
CREATE TABLE IF NOT EXISTS mcp.grants (
 id uuid PRIMARY KEY, owner_id bigint NOT NULL CHECK(owner_id>0),
 client_id text NOT NULL REFERENCES mcp.clients, resource text NOT NULL,
 scopes text[] NOT NULL, expires_at timestamptz NOT NULL, revoked_at timestamptz
);
ALTER TABLE mcp.grants ADD COLUMN IF NOT EXISTS confirmation_version integer NOT NULL DEFAULT 0;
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

-- A save intent and its dispatch lease share one durable row. Only the selected
-- confirmation channel may transition awaiting_confirmation to accepted.
CREATE TABLE IF NOT EXISTS mcp.operations (
 command_id uuid PRIMARY KEY, operation_id uuid NOT NULL,
 owner_id bigint NOT NULL, client_id text NOT NULL, grant_id uuid NOT NULL REFERENCES mcp.grants,
 action text NOT NULL, fingerprint bytea NOT NULL, digest text NOT NULL, needs_read boolean NOT NULL,
 payload bytea, expires_at timestamptz NOT NULL, state text NOT NULL,
 attempt int NOT NULL DEFAULT 0, due timestamptz, strategy_id bigint, version_id bigint,
 reason text NOT NULL DEFAULT '', UNIQUE(owner_id,client_id,operation_id)
);
-- A pending operation has exactly one confirmation channel.
ALTER TABLE mcp.operations ADD COLUMN IF NOT EXISTS form_pending boolean NOT NULL DEFAULT false;
CREATE INDEX IF NOT EXISTS operation_due ON mcp.operations(due) WHERE due IS NOT NULL;
CREATE INDEX IF NOT EXISTS operation_wait ON mcp.operations(grant_id,expires_at) WHERE state='awaiting_confirmation';
CREATE OR REPLACE FUNCTION mcp.cancel_pending() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 UPDATE mcp.operations SET state='rejected', reason='REVOKED',payload=NULL
 WHERE grant_id=NEW.id AND state='awaiting_confirmation';
 RETURN NEW;
END $$;
CREATE OR REPLACE TRIGGER cancel_intents AFTER UPDATE OF revoked_at ON mcp.grants
 FOR EACH ROW WHEN (OLD.revoked_at IS NULL AND NEW.revoked_at IS NOT NULL)
 EXECUTE FUNCTION mcp.cancel_pending();
-- Only the initial event of a legacy operation has a deterministic request ID.
ALTER TABLE mcp.audit_events ADD COLUMN IF NOT EXISTS operation_id uuid;
UPDATE mcp.audit_events a SET operation_id=o.operation_id
 FROM mcp.operations o JOIN mcp.grants g ON g.id=o.grant_id
 WHERE a.operation_id IS NULL AND a.request_id=o.command_id
 AND a.owner_id=o.owner_id AND a.client_id=o.client_id AND a.resource=g.resource AND a.action=o.action;
CREATE INDEX IF NOT EXISTS audit_by_operation ON mcp.audit_events(owner_id,resource,operation_id,seq DESC)
 WHERE operation_id IS NOT NULL;
CREATE OR REPLACE FUNCTION mcp.record_operation() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF TG_OP='INSERT' OR OLD.state IS DISTINCT FROM NEW.state THEN
 INSERT INTO mcp.audit_events(request_id,owner_id,client_id,resource,action,outcome,operation_id)
 SELECT CASE WHEN TG_OP='INSERT' THEN NEW.command_id ELSE gen_random_uuid() END,NEW.owner_id,NEW.client_id,resource,NEW.action,NEW.state,NEW.operation_id
 FROM mcp.grants WHERE id=NEW.grant_id;
 END IF;
 RETURN NEW;
END $$;
CREATE OR REPLACE TRIGGER operation_audit AFTER INSERT OR UPDATE ON mcp.operations
 FOR EACH ROW EXECUTE FUNCTION mcp.record_operation();

-- Explicit pilot entitlements. Missing rows never grant new compute.
CREATE TABLE IF NOT EXISTS mcp.compute_limits(
 owner_id bigint PRIMARY KEY, daily_limit integer NOT NULL CHECK(daily_limit>=0), expires_at timestamptz NOT NULL
);
ALTER TABLE mcp.operations ADD COLUMN IF NOT EXISTS job_id bigint,
 ADD COLUMN IF NOT EXISTS accepted_at timestamptz DEFAULT clock_timestamp(),
 ADD COLUMN IF NOT EXISTS job_status text NOT NULL DEFAULT '';
CREATE TABLE IF NOT EXISTS mcp.run_preview(
 id uuid PRIMARY KEY, grant_id uuid NOT NULL REFERENCES mcp.grants, digest text NOT NULL,
 expires_at timestamptz NOT NULL, command_id uuid UNIQUE
);
CREATE TABLE IF NOT EXISTS mcp.usage_ledger(
 command_id uuid PRIMARY KEY REFERENCES mcp.operations, owner_id bigint NOT NULL,
 grant_id uuid NOT NULL, period date NOT NULL, state text NOT NULL CHECK(state IN ('held','consumed','released')),
 created_at timestamptz NOT NULL DEFAULT clock_timestamp(), settled_at timestamptz
);
CREATE INDEX IF NOT EXISTS account_period ON mcp.usage_ledger(owner_id,period);
CREATE INDEX IF NOT EXISTS grant_usage ON mcp.usage_ledger(grant_id);
ALTER TABLE mcp.usage_ledger
 ADD COLUMN IF NOT EXISTS delivery_failures integer NOT NULL DEFAULT 0,
 ADD COLUMN IF NOT EXISTS settlement_revision bigint NOT NULL DEFAULT 0,
 ADD COLUMN IF NOT EXISTS settlement_version int NOT NULL DEFAULT 1,
 ADD COLUMN IF NOT EXISTS job_id bigint,
 ADD COLUMN IF NOT EXISTS settled_generation bigint,
 ADD COLUMN IF NOT EXISTS decision text,
 ADD COLUMN IF NOT EXISTS next_check timestamptz DEFAULT now(),
 ADD COLUMN IF NOT EXISTS acknowledged boolean NOT NULL DEFAULT false;
UPDATE mcp.usage_ledger SET settlement_revision=1 WHERE decision IS NOT NULL AND settlement_revision=0;
CREATE UNIQUE INDEX IF NOT EXISTS ledger_job ON mcp.usage_ledger(job_id) WHERE job_id IS NOT NULL;
CREATE INDEX IF NOT EXISTS ledger_due ON mcp.usage_ledger(next_check) WHERE NOT acknowledged AND settlement_version=2;
CREATE OR REPLACE FUNCTION mcp.settle_run() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF NEW.state='succeeded' THEN
   UPDATE mcp.usage_ledger SET job_id=NEW.job_id,next_check=now()
   WHERE command_id=NEW.command_id AND settlement_version=2 AND state='held';
   IF FOUND THEN RETURN NEW; END IF;
 END IF;
 UPDATE mcp.usage_ledger SET state=CASE WHEN NEW.state='succeeded' THEN 'consumed' ELSE 'released' END,
 settled_at=clock_timestamp() WHERE command_id=NEW.command_id AND state='held';
 IF NOT FOUND THEN RAISE EXCEPTION 'missing reservation'; END IF;
 IF NEW.state='succeeded' THEN
 INSERT INTO mcp.audit_events(request_id,owner_id,client_id,resource,action,outcome,usage_delta,operation_id)
 SELECT gen_random_uuid(),NEW.owner_id,NEW.client_id,resource,'backtest_run','charged',1,NEW.operation_id FROM mcp.grants WHERE id=NEW.grant_id;
 END IF;
 RETURN NEW;
END $$;
CREATE OR REPLACE TRIGGER settle_run AFTER UPDATE OF state ON mcp.operations FOR EACH ROW
 WHEN (NEW.action='backtest_run' AND OLD.state='dispatching' AND NEW.state IN ('succeeded','rejected'))
 EXECUTE FUNCTION mcp.settle_run();

CREATE TABLE IF NOT EXISTS mcp.quota_audit(
 owner_id bigint NOT NULL, version bigint NOT NULL, actor_id bigint NOT NULL,
 old_limit integer NOT NULL, old_source text NOT NULL,
 new_limit integer NOT NULL, new_source text NOT NULL,
 reason text NOT NULL, changed_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 PRIMARY KEY(owner_id,version)
);

ALTER TABLE mcp.run_preview ADD COLUMN IF NOT EXISTS release_due timestamptz;
CREATE INDEX IF NOT EXISTS preview_unused ON mcp.run_preview(expires_at) WHERE command_id IS NULL;
-- Operator opt-in only. Never infer the cutover set from old charges.
CREATE TABLE IF NOT EXISTS mcp.managed_inflight (
 command_id uuid PRIMARY KEY REFERENCES mcp.usage_ledger,
 owner_id bigint NOT NULL, job_id bigint NOT NULL UNIQUE,
 original_charge bigint UNIQUE NOT NULL REFERENCES mcp.audit_events(seq),
 enrolled_at timestamptz NOT NULL DEFAULT clock_timestamp()
);
CREATE OR REPLACE FUNCTION mcp.manage_inflight(cmd uuid, actor bigint, job bigint)
RETURNS boolean LANGUAGE plpgsql AS $$
DECLARE debit bigint;
BEGIN
 PERFORM pg_advisory_xact_lock(1296257056, hashint8(actor));
 IF EXISTS(SELECT FROM mcp.managed_inflight WHERE command_id=cmd AND owner_id=actor AND job_id=job) THEN
   RETURN true;
 END IF;
 SELECT a.seq INTO debit
 FROM mcp.usage_ledger l JOIN mcp.operations o USING(command_id)
 JOIN mcp.audit_events a ON a.operation_id=o.operation_id AND a.owner_id=o.owner_id AND a.client_id=o.client_id
 WHERE l.command_id=cmd AND l.owner_id=actor AND o.owner_id=actor AND o.job_id=job AND o.grant_id=l.grant_id
 AND l.state='consumed' AND l.settlement_version=1 AND l.job_id IS NULL
 AND o.action='backtest_run' AND o.state='succeeded' AND a.action=o.action AND a.outcome='charged' AND a.usage_delta=1
 FOR UPDATE OF l;
 IF NOT FOUND THEN RETURN false; END IF;
 INSERT INTO mcp.managed_inflight(command_id,owner_id,job_id,original_charge) VALUES(cmd,actor,job,debit);
 UPDATE mcp.usage_ledger SET settlement_version=2, job_id=job, next_check=now() WHERE command_id=cmd;
 RETURN true;
END $$;
REVOKE ALL ON FUNCTION mcp.manage_inflight(uuid,bigint,bigint) FROM PUBLIC;
