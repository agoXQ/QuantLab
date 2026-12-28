CREATE TABLE IF NOT EXISTS data_version (
    version     VARCHAR(32) PRIMARY KEY,
    description TEXT,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS security (
    id             BIGSERIAL PRIMARY KEY,
    stock_code     VARCHAR(32) NOT NULL,
    stock_name     VARCHAR(128),
    market         VARCHAR(8) NOT NULL DEFAULT 'CN',
    exchange       VARCHAR(32),
    asset_type     VARCHAR(16) NOT NULL DEFAULT 'STOCK',
    industry       VARCHAR(128),
    listing_date   DATE,
    delisting_date DATE,
    status         VARCHAR(16) NOT NULL DEFAULT 'LISTED',
    created_at     TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at     TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE UNIQUE INDEX IF NOT EXISTS uq_security_code ON security (stock_code);
CREATE INDEX IF NOT EXISTS idx_security_market ON security (market, asset_type);

CREATE TABLE IF NOT EXISTS trading_calendar (
    trade_date DATE PRIMARY KEY,
    is_open    BOOLEAN NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS market_bar (
    stock_code   VARCHAR(32) NOT NULL,
    trade_date   DATE        NOT NULL,
    period       VARCHAR(8)  NOT NULL,
    open_price   DECIMAL(20,6),
    high_price   DECIMAL(20,6),
    low_price    DECIMAL(20,6),
    close_price  DECIMAL(20,6),
    volume       BIGINT,
    amount       DECIMAL(20,4),
    adj_factor   DECIMAL(20,6),
    data_version VARCHAR(32) NOT NULL DEFAULT '',
    created_at   TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

\timing
INSERT INTO security(stock_code,listing_date) SELECT lpad(i::text,6,'0'),'2019-01-01' FROM generate_series(1,5000) i;
INSERT INTO trading_calendar SELECT d,extract(isodow from d) <= 5,now() FROM generate_series('2020-09-01'::date,'2025-12-31'::date,'1 day') d;
INSERT INTO market_bar(stock_code,trade_date,period,open_price,high_price,low_price,close_price,volume,amount,adj_factor,data_version)
SELECT stock_code,trade_date,'day',p,p+0.25,p-0.25,p,1000000, p*1000000,1,'price-test'
FROM security CROSS JOIN trading_calendar CROSS JOIN LATERAL
 (SELECT (1000 + stock_code::int%1000 + (stock_code::int*13 + (trade_date-'2020-09-01'::date))%23)::numeric/100 AS p OFFSET 0) x
WHERE is_open ORDER BY :sort1,:sort2;
CREATE UNIQUE INDEX uq_market_bar ON market_bar (stock_code, trade_date, period, data_version);
CREATE INDEX idx_market_bar_code_date ON market_bar (stock_code, trade_date DESC);
VACUUM ANALYZE market_bar;
ANALYZE trading_calendar;
ANALYZE security;
SELECT count(*),min(trade_date),max(trade_date),pg_total_relation_size('market_bar') FROM market_bar;
SELECT count(*) FROM trading_calendar WHERE is_open and trade_date >= '2021-01-01';
SELECT attname,correlation FROM pg_stats WHERE tablename='market_bar' AND attname IN ('stock_code','trade_date');
ALTER DATABASE :db SET default_transaction_read_only=true;
