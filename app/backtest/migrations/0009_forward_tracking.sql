ALTER TABLE forward_accounts ADD COLUMN IF NOT EXISTS removed_at timestamptz
 CHECK (removed_at IS NULL OR status IN ('stopped','withdrawn','finished'));
CREATE INDEX IF NOT EXISTS forward_tracking ON forward_accounts(owner_id,id DESC)
 WHERE status IN ('scheduled','active');
CREATE INDEX IF NOT EXISTS forward_history ON forward_accounts(owner_id,id DESC)
 WHERE removed_at IS NULL AND status IN ('stopped','withdrawn','finished');
CREATE TABLE IF NOT EXISTS forward_owner_locks(owner_id bigint PRIMARY KEY);

ALTER TABLE forward_seasons
 ADD COLUMN IF NOT EXISTS kind text NOT NULL DEFAULT 'legacy',
 ADD COLUMN IF NOT EXISTS month_key date,
 ADD COLUMN IF NOT EXISTS bootstrap boolean NOT NULL DEFAULT false,
 ADD COLUMN IF NOT EXISTS opened_at timestamptz,
 ADD COLUMN IF NOT EXISTS closed_at timestamptz,
 ADD COLUMN IF NOT EXISTS created_by bigint,
 ADD COLUMN IF NOT EXISTS close_reason text,
 ADD COLUMN IF NOT EXISTS calendar_gap date,
 ADD COLUMN IF NOT EXISTS calendar_digest text;
CREATE UNIQUE INDEX IF NOT EXISTS forward_month ON forward_seasons(month_key);
DO $$
BEGIN
 IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conrelid='forward_seasons'::regclass AND conname='forward_source') THEN
 ALTER TABLE forward_seasons ADD CONSTRAINT forward_source CHECK (
 (kind='legacy' AND month_key IS NULL) OR
 (capital=1000000 AND rules_version='daily-v1' AND opened_at IS NOT NULL AND calendar_digest IS NOT NULL AND
 ((kind='monthly' AND created_by IS NULL AND month_key IS NOT NULL AND month_key=date_trunc('month',starts::timestamp)::date)
 OR (kind='manual' AND created_by IS NOT NULL AND month_key IS NULL))));
 END IF;
 IF NOT EXISTS (SELECT 1 FROM pg_trigger WHERE tgrelid='forward_seasons'::regclass AND tgname='forward_publication_immutable') THEN
 CREATE TRIGGER forward_publication_immutable BEFORE UPDATE OF kind,title,month_key,opened_at,created_by,calendar_digest,bootstrap ON forward_seasons
 FOR EACH ROW EXECUTE FUNCTION forward_reject_mutation();
 END IF;
END $$;
CREATE TABLE IF NOT EXISTS forward_schedule_state(
 singleton boolean PRIMARY KEY DEFAULT true CHECK(singleton), revision bigint NOT NULL DEFAULT 0,
 next_month date, checked_at timestamptz, succeeded_at timestamptz, missing_day date, problem text);
INSERT INTO forward_schedule_state DEFAULT VALUES ON CONFLICT DO NOTHING;
CREATE TABLE IF NOT EXISTS forward_contest_admins(owner_id bigint PRIMARY KEY, enabled boolean NOT NULL DEFAULT false);
CREATE TABLE IF NOT EXISTS forward_season_audit(
 season_id bigint PRIMARY KEY REFERENCES forward_seasons, actor bigint NOT NULL,
 request_ref text NOT NULL, recorded_at timestamptz NOT NULL DEFAULT clock_timestamp(), result text NOT NULL);
