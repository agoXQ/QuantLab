CREATE TABLE IF NOT EXISTS market_account_formula_access (
    owner_id BIGINT PRIMARY KEY,
    epoch BIGINT NOT NULL DEFAULT 1,
    enabled BOOLEAN NOT NULL DEFAULT TRUE
);
CREATE TABLE IF NOT EXISTS market_account_formula_snapshot (
    revision BIGSERIAL PRIMARY KEY,
    owner_id BIGINT NOT NULL REFERENCES market_account_formula_access (owner_id),
    epoch BIGINT NOT NULL,
    visible_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(),
    payload JSONB NOT NULL
);
CREATE INDEX IF NOT EXISTS market_account_formula_snapshot_visible_idx
    ON market_account_formula_snapshot (owner_id, epoch, visible_at DESC, revision DESC);
