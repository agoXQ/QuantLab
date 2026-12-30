-- Source-specific history and its operational state. Application market_bar
-- and data_version are separate until an explicit publication is implemented.
CREATE SCHEMA IF NOT EXISTS market_ingest;

CREATE TABLE IF NOT EXISTS market_ingest.batch (
    source text NOT NULL,
    dataset text NOT NULL,
    trade_date date NOT NULL,
    status text NOT NULL CHECK (status IN ('complete', 'empty', 'partial', 'failed')),
    row_count integer NOT NULL DEFAULT 0 CHECK (row_count >= 0),
    attempts integer NOT NULL DEFAULT 1 CHECK (attempts > 0),
    last_attempt_at timestamptz NOT NULL DEFAULT now(),
    last_success_at timestamptz,
    detail text NOT NULL DEFAULT '',
    PRIMARY KEY (source, dataset, trade_date)
);

ALTER TABLE market_ingest.batch ADD COLUMN IF NOT EXISTS field_version integer NOT NULL DEFAULT 1;

CREATE TABLE IF NOT EXISTS market_ingest.request_budget (
    source text NOT NULL,
    budget_date date NOT NULL,
    calls integer NOT NULL CHECK (calls > 0),
    PRIMARY KEY (source, budget_date)
);

-- Keep the vendor's full ts_code and native vol/amount units.
CREATE TABLE IF NOT EXISTS market_ingest.daily_price (
    source text NOT NULL,
    dataset text NOT NULL CHECK (dataset IN ('daily', 'index_daily', 'fund_daily')),
    trade_date date NOT NULL,
    ts_code text NOT NULL,
    open numeric,
    high numeric,
    low numeric,
    close numeric,
    pre_close numeric,
    pct_chg numeric,
    vol numeric,
    amount numeric,
    PRIMARY KEY (source, dataset, trade_date, ts_code)
);
CREATE INDEX IF NOT EXISTS idx_daily_price_symbol_date
    ON market_ingest.daily_price (source, dataset, ts_code, trade_date DESC);

CREATE TABLE IF NOT EXISTS market_ingest.stock_daily_metric (
    source text NOT NULL,
    trade_date date NOT NULL,
    ts_code text NOT NULL,
    turnover_rate numeric,
    pe numeric,
    pe_ttm numeric,
    pb numeric,
    ps numeric,
    ps_ttm numeric,
    dv_ratio numeric,
    total_mv numeric,
    circ_mv numeric,
    PRIMARY KEY (source, trade_date, ts_code)
);
CREATE INDEX IF NOT EXISTS idx_stock_daily_metric_symbol_date
    ON market_ingest.stock_daily_metric (source, ts_code, trade_date DESC);

-- Trade direction volumes are stored in shares.
CREATE TABLE IF NOT EXISTS market_ingest.stock_trade_direction (
    source text NOT NULL,
    trade_date date NOT NULL,
    ts_code text NOT NULL,
    inner_volume numeric CHECK (inner_volume >= 0),
    outer_volume numeric CHECK (outer_volume >= 0),
    PRIMARY KEY (source, trade_date, ts_code)
);

CREATE TABLE IF NOT EXISTS market_ingest.etf_daily_share (
    source text NOT NULL,
    trade_date date NOT NULL,
    ts_code text NOT NULL,
    etf_name text,
    exchange text,
    total_share numeric,
    total_size numeric,
    nav numeric,
    close numeric,
    PRIMARY KEY (source, trade_date, ts_code)
);
CREATE INDEX IF NOT EXISTS idx_etf_daily_share_symbol_date
    ON market_ingest.etf_daily_share (source, ts_code, trade_date DESC);

CREATE TABLE IF NOT EXISTS market_ingest.security_reference (
    source text NOT NULL,
    dataset text NOT NULL CHECK (dataset IN ('stock_basic', 'etf_basic')),
    ts_code text NOT NULL,
    name text,
    exchange text,
    list_date date,
    list_status text NOT NULL,
    refreshed_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (source, dataset, ts_code, list_status)
);

ALTER TABLE market_ingest.security_reference ADD COLUMN IF NOT EXISTS index_code text;
ALTER TABLE market_ingest.security_reference ADD COLUMN IF NOT EXISTS index_name text;

CREATE TABLE IF NOT EXISTS market_ingest.sector_daily (
    source text NOT NULL, trade_date date NOT NULL, ts_code text NOT NULL,
    close numeric, pct_change numeric, amount numeric, category text,
    PRIMARY KEY (source, trade_date, ts_code)
);
CREATE INDEX IF NOT EXISTS idx_sector_history
    ON market_ingest.sector_daily (source, ts_code, trade_date DESC);

CREATE TABLE IF NOT EXISTS market_ingest.sector_label (
    source text NOT NULL, trade_date date NOT NULL, ts_code text NOT NULL,
    name text, idx_type text, up_num integer, down_num integer,
    PRIMARY KEY (source, trade_date, ts_code)
);
CREATE INDEX IF NOT EXISTS idx_sector_label_history
    ON market_ingest.sector_label (source, ts_code, trade_date DESC);

CREATE TABLE IF NOT EXISTS market_ingest.sector_member (
    source text NOT NULL, trade_date date NOT NULL, ts_code text NOT NULL,
    con_code text NOT NULL, name text,
    PRIMARY KEY (source, trade_date, ts_code, con_code)
);

CREATE TABLE IF NOT EXISTS market_ingest.market_overview (
    source text NOT NULL, trade_date date NOT NULL,
    stock_count integer NOT NULL, up_count integer NOT NULL, down_count integer NOT NULL,
    flat_count integer NOT NULL, unclassified_count integer NOT NULL, amount_yuan numeric,
    PRIMARY KEY (source, trade_date)
);
-- Existing staged days become visible after upgrading without re-fetching them.
WITH missing AS MATERIALIZED (
    SELECT b.source,b.trade_date FROM market_ingest.batch b
    WHERE b.dataset='daily' AND b.last_success_at IS NOT NULL
      AND NOT EXISTS (SELECT 1 FROM market_ingest.market_overview o WHERE o.source=b.source AND o.trade_date=b.trade_date)
)
INSERT INTO market_ingest.market_overview
SELECT p.source,p.trade_date,count(*), count(*) FILTER (WHERE pct_chg>0),
       count(*) FILTER (WHERE pct_chg<0), count(*) FILTER (WHERE pct_chg=0),
       count(*) FILTER (WHERE pct_chg IS NULL),sum(amount)*1000
FROM missing b JOIN market_ingest.daily_price p
    ON p.source=b.source AND p.dataset='daily' AND p.trade_date=b.trade_date
GROUP BY p.source,p.trade_date
ON CONFLICT DO NOTHING;

CREATE TABLE IF NOT EXISTS market_ingest.session (
    source text NOT NULL,
    trade_date date NOT NULL,
    is_open boolean NOT NULL,
    PRIMARY KEY (source, trade_date)
);

CREATE SCHEMA IF NOT EXISTS market_research;
CREATE TABLE IF NOT EXISTS market_research.watch_stock (
    owner_id bigint NOT NULL,
    stock_code text NOT NULL,
    stock_name text NOT NULL,
    exchange text NOT NULL,
    industry text NOT NULL,
    added_at timestamptz,
    PRIMARY KEY (owner_id, stock_code)
);
CREATE TABLE IF NOT EXISTS market_research.signal_batch (
    id bigint GENERATED BY DEFAULT AS IDENTITY PRIMARY KEY,
    owner_id bigint NOT NULL,
    strategy_id bigint NOT NULL,
    version_id bigint NOT NULL,
    trade_date date NOT NULL,
    formula_hash text NOT NULL,
    data_version text NOT NULL,
    universe_size integer NOT NULL,
    universe_filter jsonb NOT NULL,
    saved_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (owner_id,strategy_id,version_id,trade_date)
);
CREATE INDEX IF NOT EXISTS idx_research_signal_batches
    ON market_research.signal_batch (owner_id,strategy_id,trade_date DESC,id DESC);
CREATE TABLE IF NOT EXISTS market_research.signal (
    batch_id bigint NOT NULL REFERENCES market_research.signal_batch(id) ON DELETE CASCADE,
    stock_code text NOT NULL,
    stock_name text NOT NULL,
    rank integer NOT NULL,
    score double precision,
    PRIMARY KEY (batch_id,stock_code)
);

CREATE TABLE IF NOT EXISTS market_ingest.stock_forecast (
    id bigint GENERATED BY DEFAULT AS IDENTITY PRIMARY KEY,
    stock_code text NOT NULL,
    as_of date NOT NULL,
    model text NOT NULL,
    document jsonb NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (stock_code, as_of, model)
);

CREATE TABLE IF NOT EXISTS market_research.stock_prediction_vote (
    stock_code text NOT NULL,
    vote_date date NOT NULL,
    user_id bigint NOT NULL CHECK (user_id > 0),
    direction text NOT NULL CHECK (direction IN ('up', 'down')),
    PRIMARY KEY (stock_code, vote_date, user_id)
);

-- Monetary values are normalized to yuan at ingest.
CREATE TABLE IF NOT EXISTS market_ingest.money_flow (
    source text NOT NULL,
    scope text NOT NULL CHECK (scope IN ('moneyflow_mkt_dc','moneyflow_ind_dc','moneyflow_dc')),
    trade_date date NOT NULL,
    code text NOT NULL,
    name text,
    category text,
    pct_change numeric,
    net_amount numeric,
    net_amount_rate numeric,
    super_large_net numeric,
    large_net numeric,
    medium_net numeric,
    small_net numeric,
    PRIMARY KEY (source,scope,trade_date,code)
);

ALTER TABLE market_ingest.stock_daily_metric ADD COLUMN IF NOT EXISTS volume_ratio numeric;
ALTER TABLE market_ingest.stock_daily_metric ADD COLUMN IF NOT EXISTS turnover_rate_f numeric;
ALTER TABLE market_ingest.stock_daily_metric ADD COLUMN IF NOT EXISTS total_share numeric;
ALTER TABLE market_ingest.stock_daily_metric ADD COLUMN IF NOT EXISTS float_share numeric;
ALTER TABLE market_ingest.stock_daily_metric ADD COLUMN IF NOT EXISTS free_share numeric;
ALTER TABLE market_ingest.stock_daily_metric ADD COLUMN IF NOT EXISTS dv_ttm numeric;

CREATE TABLE IF NOT EXISTS market_ingest.stock_price_limit (
    source text NOT NULL, trade_date date NOT NULL, ts_code text NOT NULL,
    up_limit numeric, down_limit numeric,
    PRIMARY KEY (source, trade_date, ts_code)
);

CREATE TABLE IF NOT EXISTS market_ingest.stock_st (
    source text NOT NULL, trade_date date NOT NULL, ts_code text NOT NULL, name text,
    PRIMARY KEY (source, trade_date, ts_code)
);

CREATE TABLE IF NOT EXISTS market_ingest.stock_suspension (
    source text NOT NULL, trade_date date NOT NULL, ts_code text NOT NULL,
    suspend_type text NOT NULL CHECK (suspend_type IN ('S','R')),
    suspend_timing text NOT NULL,
    PRIMARY KEY (source, trade_date, ts_code, suspend_type, suspend_timing)
);

CREATE OR REPLACE VIEW market_ingest.coverage AS
SELECT source, dataset,
       min(trade_date) FILTER (WHERE last_success_at IS NOT NULL) AS first_loaded_date,
       max(trade_date) FILTER (WHERE last_success_at IS NOT NULL) AS last_loaded_date,
       count(*) FILTER (WHERE status = 'complete' AND field_version >=
           CASE WHEN dataset IN ('daily_basic','moneyflow_dc') THEN 2 ELSE 1 END) AS complete_days,
       count(*) FILTER (WHERE status <> 'complete' OR field_version <
           CASE WHEN dataset IN ('daily_basic','moneyflow_dc') THEN 2 ELSE 1 END) AS pending_days,
       max(last_success_at) AS last_success_at
FROM market_ingest.batch
GROUP BY source, dataset;

-- Append-only data for point-in-time readers. The legacy tables above are
-- updated in the same transaction for existing consumers.
CREATE TABLE IF NOT EXISTS market_ingest.daily_revision (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    source text NOT NULL,
    dataset text NOT NULL,
    trade_date date NOT NULL,
    field_version integer NOT NULL,
    visible_at timestamptz NOT NULL,
    observed_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    row_count integer NOT NULL CHECK (row_count >= 0),
    fingerprint text NOT NULL,
    withdrawn boolean NOT NULL DEFAULT false,
    CHECK (visible_at <= observed_at)
);
-- Existing publishers supply complete daily images. A correction feed must
-- explicitly select partial and include object keys even for withdrawals.
ALTER TABLE market_ingest.daily_revision ADD COLUMN IF NOT EXISTS revision_scope text
 NOT NULL DEFAULT 'full' CHECK (revision_scope IN ('full','partial'));
CREATE INDEX IF NOT EXISTS idx_daily_revision_selection
    ON market_ingest.daily_revision (source, dataset, trade_date, visible_at DESC, id DESC);
CREATE INDEX IF NOT EXISTS idx_daily_revision_snapshot
    ON market_ingest.daily_revision (source, id DESC);

CREATE TABLE IF NOT EXISTS market_ingest.daily_revision_row (
    revision_id bigint NOT NULL REFERENCES market_ingest.daily_revision(id),
    ordinal integer NOT NULL,
    object_code text NOT NULL,
    payload jsonb NOT NULL,
    PRIMARY KEY (revision_id, ordinal)
);
CREATE INDEX IF NOT EXISTS idx_daily_revision_row_object
    ON market_ingest.daily_revision_row (revision_id, object_code);
CREATE INDEX IF NOT EXISTS idx_daily_revision_row_code
    ON market_ingest.daily_revision_row (object_code, revision_id) WHERE payload ? 'ann_date';

CREATE TABLE IF NOT EXISTS market_ingest.daily_attempt (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    source text NOT NULL,
    dataset text NOT NULL,
    trade_date date NOT NULL,
    status text NOT NULL,
    detail text NOT NULL,
    row_count integer NOT NULL,
    attempted_at timestamptz NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_daily_attempt_session
    ON market_ingest.daily_attempt (source, dataset, trade_date, attempted_at DESC);

-- Scheduling only. Never publish future dates as historical market sessions.
CREATE TABLE IF NOT EXISTS market_ingest.forward_calendar (
 source text NOT NULL, exchange text NOT NULL, trade_date date NOT NULL,
 is_open boolean NOT NULL, batch text NOT NULL, fetched_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 revision bigint NOT NULL DEFAULT 1, PRIMARY KEY(source,exchange,trade_date)
);
CREATE TABLE IF NOT EXISTS market_ingest.suspension_correction (
 old_id bigint PRIMARY KEY REFERENCES market_ingest.daily_revision(id),
 new_id bigint UNIQUE NOT NULL REFERENCES market_ingest.daily_revision(id),
 old_hash text NOT NULL,new_hash text NOT NULL,notice text NOT NULL,
 old_timing text NOT NULL,corrected_at timestamptz NOT NULL DEFAULT clock_timestamp()
);
