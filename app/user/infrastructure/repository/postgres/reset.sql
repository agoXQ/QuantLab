ALTER TABLE app_user ADD COLUMN IF NOT EXISTS session_version bigint NOT NULL DEFAULT 0 CHECK(session_version>=0);
ALTER TABLE app_user ADD COLUMN IF NOT EXISTS eligibility_version bigint NOT NULL DEFAULT 0 CHECK(eligibility_version>=0);
CREATE OR REPLACE FUNCTION auth_bump_eligibility() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF (NEW.email,NEW.password_hash,NEW.status) IS DISTINCT FROM (OLD.email,OLD.password_hash,OLD.status)
 THEN NEW.eligibility_version := OLD.eligibility_version+1; END IF;
 RETURN NEW;
END $$;
CREATE OR REPLACE TRIGGER auth_bump BEFORE UPDATE ON app_user FOR EACH ROW EXECUTE FUNCTION auth_bump_eligibility();

CREATE TABLE IF NOT EXISTS auth_reset_policy (
 singleton boolean PRIMARY KEY DEFAULT true CHECK(singleton),
 revision bigint NOT NULL DEFAULT 0, enabled boolean NOT NULL DEFAULT false,
 protected_ids bigint[] NOT NULL DEFAULT '{1}' CHECK(1=ANY(protected_ids)), config_digest text NOT NULL DEFAULT ''
);
-- FOR SHARE needs UPDATE privilege on at least one column.
ALTER TABLE auth_reset_policy ADD COLUMN IF NOT EXISTS lock_marker boolean DEFAULT false;
INSERT INTO auth_reset_policy(singleton) VALUES(true) ON CONFLICT DO NOTHING;
CREATE TABLE IF NOT EXISTS auth_reset_link (
 target_id bigint PRIMARY KEY, issue_id uuid UNIQUE NOT NULL, issuer_id bigint NOT NULL CHECK(issuer_id=1),
 actor_version bigint NOT NULL, target_version bigint NOT NULL,
 issued_at timestamptz NOT NULL, expires_at timestamptz NOT NULL, closed_at timestamptz,
 state text NOT NULL CHECK(state IN ('PENDING','USED','REVOKED','INVALIDATED','EXPIRED')),
 token_digest bytea UNIQUE CHECK(octet_length(token_digest)=32),
 CHECK((state='PENDING')=(token_digest IS NOT NULL))
);
CREATE TABLE IF NOT EXISTS auth_reset_audit (
 event_id bigserial PRIMARY KEY, request_id uuid NOT NULL, issue_id uuid,
 at timestamptz NOT NULL DEFAULT clock_timestamp(), action text NOT NULL, result text NOT NULL,
 actor_type text NOT NULL, actor_id bigint, issuer_id bigint, target_id bigint, method text, reason text
);
CREATE INDEX IF NOT EXISTS auth_reset_history ON auth_reset_audit(target_id,at);
CREATE INDEX IF NOT EXISTS auth_reset_request ON auth_reset_audit(request_id);
CREATE TABLE IF NOT EXISTS auth_reset_limit (
 bucket text PRIMARY KEY, stamps timestamptz[] NOT NULL DEFAULT '{}'
);
REVOKE ALL ON auth_reset_policy,auth_reset_link,auth_reset_limit,auth_reset_audit FROM PUBLIC;

-- Policy changes are serialized against every reset. Reverting a permission
-- change must never resurrect a previously issued credential.
CREATE OR REPLACE FUNCTION auth_reset_policy_change() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF (OLD.enabled,OLD.protected_ids,OLD.config_digest) IS DISTINCT FROM
    (NEW.enabled,NEW.protected_ids,NEW.config_digest) THEN
   NEW.revision := OLD.revision + 1;
   UPDATE app_user SET eligibility_version=eligibility_version+1
     WHERE id=ANY(NEW.protected_ids) AND NOT (id=ANY(OLD.protected_ids));
   UPDATE auth_reset_link SET state='INVALIDATED',closed_at=clock_timestamp(),token_digest=null
     WHERE state='PENDING' AND (NOT NEW.enabled OR target_id=ANY(NEW.protected_ids));
 END IF;
 RETURN NEW;
END $$;
CREATE OR REPLACE TRIGGER auth_policy_changed BEFORE UPDATE ON auth_reset_policy
 FOR EACH ROW EXECUTE FUNCTION auth_reset_policy_change();
