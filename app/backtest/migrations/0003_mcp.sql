-- Keep the operator upgrade and application bootstrap in sync.
ALTER TABLE backtest_job ADD COLUMN IF NOT EXISTS progress DOUBLE PRECISION NOT NULL DEFAULT 0;
CREATE TABLE IF NOT EXISTS backtest_preflight(
 id uuid PRIMARY KEY,owner_id bigint NOT NULL,client_id text NOT NULL,grant_id uuid NOT NULL,digest text NOT NULL,
 body bytea,created_at timestamptz NOT NULL DEFAULT now(),expires_at timestamptz NOT NULL,command_id uuid UNIQUE
);
CREATE TABLE IF NOT EXISTS backtest_command_receipt(
 command_id uuid PRIMARY KEY,owner_id bigint NOT NULL,fingerprint bytea NOT NULL,
 job_id bigint NOT NULL,job_status text NOT NULL,reason text NOT NULL,action text NOT NULL,
 created_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE IF NOT EXISTS backtest_dispatch(
 job_id bigint PRIMARY KEY REFERENCES backtest_job ON DELETE CASCADE, due timestamptz DEFAULT now(),
 generation bigint NOT NULL DEFAULT 0, lease_until timestamptz, input_digest text NOT NULL, coverage text NOT NULL,
 created_at timestamptz NOT NULL DEFAULT now()
);
ALTER TABLE backtest_dispatch ADD COLUMN IF NOT EXISTS engine_version text;
CREATE TABLE IF NOT EXISTS backtest_evidence_access (
 owner_id bigint PRIMARY KEY, kinds text[] NOT NULL, expires_at timestamptz NOT NULL
);
CREATE INDEX IF NOT EXISTS dispatch_due ON backtest_dispatch(due) WHERE due IS NOT NULL;

-- Signed detail cursors order by local trading day and immutable row id.
CREATE INDEX IF NOT EXISTS idx_order_evidence ON backtest_order
    (job_id, ((submitted_at AT TIME ZONE 'Asia/Shanghai')::date), id);
CREATE INDEX IF NOT EXISTS idx_trade_evidence ON backtest_trade
    (job_id, ((trade_time AT TIME ZONE 'Asia/Shanghai')::date), id);

CREATE INDEX IF NOT EXISTS idx_backtest_job_started_at
    ON backtest_job (started_at) WHERE started_at IS NOT NULL;

CREATE TABLE IF NOT EXISTS backtest_explain_log (
    job_id            BIGINT NOT NULL REFERENCES backtest_job(id) ON DELETE CASCADE,
    trade_date        DATE NOT NULL,
    universe_size     INT NOT NULL DEFAULT 0,
    evaluated         BOOLEAN NOT NULL DEFAULT FALSE,
    execution_mode    VARCHAR(32) NOT NULL,
    rebalance_reason  VARCHAR(64),
    buy_signals       JSONB NOT NULL DEFAULT '[]'::jsonb,
    sell_signals      JSONB NOT NULL DEFAULT '[]'::jsonb,
    ranking_signals   JSONB NOT NULL DEFAULT '[]'::jsonb,
    submitted_orders  JSONB NOT NULL DEFAULT '[]'::jsonb,
    matched_orders    JSONB NOT NULL DEFAULT '[]'::jsonb,
    trades            JSONB NOT NULL DEFAULT '[]'::jsonb,
    cash              NUMERIC(20,2) NOT NULL DEFAULT 0,
    market_value      NUMERIC(20,2) NOT NULL DEFAULT 0,
    total_asset       NUMERIC(20,2) NOT NULL DEFAULT 0,
    position_count    INT NOT NULL DEFAULT 0,
    PRIMARY KEY (job_id, trade_date)
);

CREATE INDEX IF NOT EXISTS idx_backtest_explain_log_job_date
    ON backtest_explain_log (job_id, trade_date);

CREATE TABLE IF NOT EXISTS replay_block(
 digest text PRIMARY KEY, payload bytea NOT NULL);
CREATE TABLE IF NOT EXISTS replay_manifest(
 snapshot_id text PRIMARY KEY, owner_id bigint NOT NULL, manifest bytea NOT NULL,
 state text NOT NULL DEFAULT 'ready' CHECK(state IN ('ready','retiring')), created_at timestamptz NOT NULL DEFAULT now());
CREATE TABLE IF NOT EXISTS replay_part(
 snapshot_id text REFERENCES replay_manifest ON DELETE CASCADE,
 digest text REFERENCES replay_block, PRIMARY KEY(snapshot_id,digest));
CREATE INDEX IF NOT EXISTS replay_part_digest ON replay_part(digest);
CREATE TABLE IF NOT EXISTS replay_ref(
 kind text NOT NULL, subject_id text NOT NULL, snapshot_id text NOT NULL REFERENCES replay_manifest,
 PRIMARY KEY(kind,subject_id));
CREATE INDEX IF NOT EXISTS replay_ref_snapshot ON replay_ref(snapshot_id);
-- A terminal transition and the last diagnostic commit together. Running
-- updates already hold the job row and are fenced by the repository lease.
CREATE TABLE IF NOT EXISTS backtest_attempt(
 job_id bigint NOT NULL REFERENCES backtest_job ON DELETE CASCADE,
 generation bigint NOT NULL, sequence bigint NOT NULL,
 execution jsonb NOT NULL, terminal boolean NOT NULL,
 PRIMARY KEY(job_id,generation)
);
CREATE OR REPLACE FUNCTION retain_backtest_attempt() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
 gen bigint;
 x jsonb := NEW.config->'execution';
 seq bigint := coalesce((x->>'sequence')::bigint,0);
 done boolean := NEW.status IN ('FAILED','CANCELLED','COMPLETED');
BEGIN
 IF OLD.status!='RUNNING' OR jsonb_typeof(x) IS DISTINCT FROM 'object' THEN RETURN NEW; END IF;
 SELECT generation INTO gen FROM backtest_dispatch WHERE job_id=NEW.id;
 IF gen IS NULL OR gen<=0 THEN RETURN NEW; END IF;
 INSERT INTO backtest_attempt VALUES(NEW.id,gen,seq,x,done)
 ON CONFLICT(job_id,generation) DO UPDATE
 SET sequence=excluded.sequence,execution=excluded.execution,terminal=excluded.terminal
 WHERE NOT backtest_attempt.terminal AND
 (excluded.terminal OR excluded.sequence>backtest_attempt.sequence);
 IF NOT FOUND AND NOT done THEN
   NEW.config=jsonb_set(NEW.config,'{execution}',coalesce(OLD.config->'execution','{}'::jsonb));
 END IF;
 RETURN NEW;
END $$;
CREATE OR REPLACE TRIGGER journal_execution BEFORE UPDATE OF config,status ON backtest_job
 FOR EACH ROW EXECUTE FUNCTION retain_backtest_attempt();
-- Only terminal transitions for an accepted research run produce a receipt.
CREATE TABLE IF NOT EXISTS backtest_terminal(
 command_id uuid PRIMARY KEY, job_id bigint UNIQUE NOT NULL, owner_id bigint NOT NULL,
 generation bigint NOT NULL, terminal text NOT NULL, cause text NOT NULL,
 started boolean NOT NULL, occurred_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 quota_status text NOT NULL DEFAULT 'pending'
);
ALTER TABLE backtest_terminal ADD COLUMN IF NOT EXISTS settlement_revision bigint NOT NULL DEFAULT 0;
CREATE OR REPLACE FUNCTION publish_research_terminal() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 INSERT INTO backtest_terminal(command_id,job_id,owner_id,generation,terminal,cause,started)
 SELECT c.command_id,d.job_id,c.owner_id,d.generation,NEW.status,
 CASE WHEN NEW.error_message='execution lease expired' THEN 'WORKER_LEASE_EXPIRED'
 WHEN NEW.error_message IN ('research input snapshot unavailable','research reference snapshot unavailable') THEN 'INPUT_SNAPSHOT_UNAVAILABLE'
 WHEN NEW.error_message IN ('INPUT_SNAPSHOT_CHANGED','INPUT_SNAPSHOT_UNAVAILABLE','INPUT_INTEGRITY_FAILED',
 'MARKET_DATA_READ_FAILED','WORKER_LEASE_EXPIRED','DATABASE_UNAVAILABLE','RESULT_PERSIST_FAILED')
 THEN NEW.error_message ELSE 'UNKNOWN' END,
 d.generation>0 OR OLD.status='RUNNING'
 FROM backtest_dispatch d JOIN backtest_command_receipt c ON c.job_id=d.job_id
 WHERE d.job_id=NEW.id AND c.owner_id=NEW.user_id AND c.action='backtest_run' AND c.reason=''
 ON CONFLICT(command_id) DO NOTHING;
 RETURN NEW;
END $$;
CREATE OR REPLACE TRIGGER emit_research_terminal AFTER UPDATE OF status ON backtest_job
 FOR EACH ROW WHEN (NEW.status IN ('FAILED','COMPLETED','CANCELLED') AND OLD.status IN ('CREATED','QUEUED','RUNNING'))
 EXECUTE FUNCTION publish_research_terminal();
CREATE TABLE IF NOT EXISTS backtest_worker_health(
 instance text PRIMARY KEY, configured integer NOT NULL, active integer NOT NULL, seen timestamptz NOT NULL
);
CREATE TABLE IF NOT EXISTS backtest_outcome(
 job_id bigint PRIMARY KEY, finished timestamptz NOT NULL, pool_type text NOT NULL,
 status text NOT NULL, code text NOT NULL, stage text NOT NULL, durations jsonb NOT NULL
);
CREATE INDEX IF NOT EXISTS backtest_outcome_time ON backtest_outcome(finished);
CREATE OR REPLACE FUNCTION record_backtest_outcome() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
 stop_at timestamptz := coalesce(NEW.finished_at,clock_timestamp());
 phase text := NEW.config#>>'{execution,stage}';
 failure text := NEW.config#>>'{execution,error_code}';
 elapsed jsonb;
BEGIN
 SELECT coalesce(jsonb_object_agg(key,value::numeric/1e9),'{}'::jsonb) INTO elapsed
 FROM jsonb_each_text(CASE WHEN jsonb_typeof(NEW.config#>'{execution,duration_ns}')='object' THEN NEW.config#>'{execution,duration_ns}' ELSE '{}'::jsonb END)
 WHERE key IN ('PRE_RUN_VERIFICATION','LOADING_DATA','COMPUTING','MATCHING','POST_RUN_VERIFICATION','PERSISTING')
 AND value ~ '^[0-9]{1,19}$';
 elapsed := elapsed || jsonb_build_object('queue',greatest(0,extract(epoch FROM coalesce(NEW.started_at,stop_at)-NEW.created_at)));
 IF NEW.started_at IS NOT NULL THEN
   elapsed := elapsed || jsonb_build_object('execution',greatest(0,extract(epoch FROM stop_at-NEW.started_at)));
 END IF;
 INSERT INTO backtest_outcome VALUES(
 NEW.id,stop_at,CASE WHEN cardinality(NEW.universe)>=1000 THEN 'wide' ELSE 'fixed' END,NEW.status,
 CASE WHEN failure IN ('INPUT_SNAPSHOT_CHANGED','INPUT_SNAPSHOT_UNAVAILABLE','INPUT_INTEGRITY_FAILED',
 'MARKET_DATA_READ_FAILED','WORKER_LEASE_EXPIRED','DATABASE_UNAVAILABLE','FORMULA_RUNTIME_ERROR','RESULT_PERSIST_FAILED')
 THEN failure ELSE 'UNKNOWN' END,
 CASE WHEN phase IN ('PRE_RUN_VERIFICATION','LOADING_DATA','COMPUTING','MATCHING','POST_RUN_VERIFICATION','PERSISTING')
 THEN phase ELSE 'UNKNOWN' END,elapsed) ON CONFLICT(job_id) DO NOTHING;
 RETURN NEW;
EXCEPTION WHEN OTHERS THEN
 -- Telemetry must never roll back a user's terminal transition.
 RAISE WARNING 'backtest outcome collection failed SQLSTATE %', SQLSTATE;
 RETURN NEW;
END $$;
CREATE OR REPLACE TRIGGER backtest_completed_sample AFTER UPDATE OF status ON backtest_job
 FOR EACH ROW WHEN (OLD.status IN ('CREATED','QUEUED','RUNNING') AND NEW.status IN ('COMPLETED','FAILED','CANCELLED'))
 EXECUTE FUNCTION record_backtest_outcome();
