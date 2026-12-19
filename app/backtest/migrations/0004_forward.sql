CREATE TABLE IF NOT EXISTS forward_accounts (
 id bigserial PRIMARY KEY, owner_id bigint NOT NULL, strategy_id bigint NOT NULL,
 version_id bigint NOT NULL, version_no text NOT NULL, title text NOT NULL,
 mode text NOT NULL, status text NOT NULL, capital numeric(18,2) NOT NULL CHECK(capital>0),
 first_close timestamptz NOT NULL, due timestamptz, phase text NOT NULL DEFAULT 'close',
 revision bigint NOT NULL DEFAULT 0, lease_until timestamptz, generation bigint NOT NULL DEFAULT 0,
 checkpoint jsonb NOT NULL DEFAULT '{}', blocked text, quote jsonb, checked_at timestamptz);
CREATE INDEX IF NOT EXISTS forward_owner ON forward_accounts(owner_id,id);
CREATE INDEX IF NOT EXISTS forward_due ON forward_accounts(due) WHERE due IS NOT NULL;
CREATE TABLE IF NOT EXISTS forward_snapshots(account_id bigint PRIMARY KEY REFERENCES forward_accounts, payload bytea NOT NULL, digest text NOT NULL);
CREATE TABLE IF NOT EXISTS forward_requests(owner_id bigint, op text, token text, digest text NOT NULL, result jsonb, PRIMARY KEY(owner_id,op,token));
CREATE TABLE IF NOT EXISTS forward_events(account_id bigint REFERENCES forward_accounts, day date, phase text, outcome text NOT NULL, evidence text NOT NULL, recorded_at timestamptz NOT NULL DEFAULT clock_timestamp(), PRIMARY KEY(account_id,day,phase));
CREATE TABLE IF NOT EXISTS forward_orders(account_id bigint REFERENCES forward_accounts, seq bigint, planned_at timestamptz NOT NULL, payload jsonb NOT NULL, PRIMARY KEY(account_id,seq));
CREATE TABLE IF NOT EXISTS forward_fills(account_id bigint,seq bigint,payload jsonb NOT NULL,recorded_at timestamptz DEFAULT clock_timestamp(),PRIMARY KEY(account_id,seq), FOREIGN KEY(account_id,seq) REFERENCES forward_orders);
CREATE TABLE IF NOT EXISTS forward_daily(account_id bigint REFERENCES forward_accounts,day date,equity numeric(20,2) NOT NULL,nav numeric(22,10) NOT NULL,daily_pnl numeric(20,2) NOT NULL,max_drawdown numeric(16,10) NOT NULL,PRIMARY KEY(account_id,day));
CREATE TABLE IF NOT EXISTS forward_seasons(id bigserial PRIMARY KEY,title text NOT NULL,starts date NOT NULL,ends date NOT NULL CHECK(ends>starts),capital numeric(14,2) NOT NULL CHECK(capital>0),rules_version text NOT NULL DEFAULT 'daily-v1',published date);
CREATE TABLE IF NOT EXISTS forward_entries(id bigserial PRIMARY KEY, season_id bigint REFERENCES forward_seasons,account_id bigint UNIQUE REFERENCES forward_accounts,owner_id bigint NOT NULL,strategy_id bigint NOT NULL,nickname text NOT NULL,display_name text NOT NULL,withdrawn boolean NOT NULL DEFAULT false, UNIQUE(season_id,owner_id,strategy_id));
CREATE TABLE IF NOT EXISTS forward_boards(season_id bigint REFERENCES forward_seasons, day date,items jsonb NOT NULL,PRIMARY KEY(season_id,day));

ALTER TABLE forward_daily ADD COLUMN IF NOT EXISTS benchmark_nav numeric(22,10);

-- A deployed worker may read an execution copy but never replace it in place.
CREATE OR REPLACE FUNCTION forward_reject_mutation() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 RAISE EXCEPTION 'immutable forward execution inputs';
END $$;
DO $$
BEGIN
 IF NOT EXISTS (SELECT 1 FROM pg_trigger WHERE tgrelid='forward_snapshots'::regclass AND tgname='forward_snapshot_immutable') THEN
 CREATE TRIGGER forward_snapshot_immutable BEFORE UPDATE OR DELETE ON forward_snapshots
 FOR EACH ROW EXECUTE FUNCTION forward_reject_mutation();
 END IF;
 IF NOT EXISTS (SELECT 1 FROM pg_trigger WHERE tgrelid='forward_accounts'::regclass AND tgname='forward_account_immutable') THEN
 CREATE TRIGGER forward_account_immutable BEFORE UPDATE OF owner_id,strategy_id,version_id,version_no,capital,mode,first_close ON forward_accounts
 FOR EACH ROW EXECUTE FUNCTION forward_reject_mutation();
 END IF;
 IF NOT EXISTS (SELECT 1 FROM pg_trigger WHERE tgrelid='forward_seasons'::regclass AND tgname='forward_season_immutable') THEN
 CREATE TRIGGER forward_season_immutable BEFORE UPDATE OF starts,ends,capital,rules_version ON forward_seasons
 FOR EACH ROW EXECUTE FUNCTION forward_reject_mutation();
 END IF;
END $$;
