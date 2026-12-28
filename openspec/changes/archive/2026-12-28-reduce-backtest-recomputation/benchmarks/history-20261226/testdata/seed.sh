set -euo pipefail
sed '/^\\timing/,$d' schema-source.sql > schema.sql
cat >>schema.sql <<'SQL'
ALTER TABLE market_bar ALTER COLUMN period SET DEFAULT 'day',ALTER COLUMN data_version SET DEFAULT 'tdx-none-64e4a632',ALTER COLUMN adj_factor SET DEFAULT 1;
INSERT INTO data_version (version,description) VALUES ('tdx-none-64e4a632','TDX unadjusted 2020-2025');
SQL
{
cat schema.sql
echo '\copy security(stock_code,exchange,listing_date) FROM STDIN'
cat stocks.tsv
echo '\.'
echo '\copy trading_calendar(trade_date,is_open) FROM STDIN'
cat days.tsv
echo '\.'
echo '\copy market_bar(stock_code,trade_date,open_price,high_price,low_price,close_price,volume,amount) FROM STDIN'
cat quotes.tsv
echo '\.'
sed -n '/^CREATE UNIQUE INDEX uq_market_bar/,/^ALTER DATABASE/{ /^ALTER DATABASE/!p; }' schema-source.sql
echo "SELECT count(*),count(distinct stock_code),min(trade_date),max(trade_date),count(*) FILTER(WHERE volume<=0 OR least(low_price,open_price,close_price)<=0 OR high_price<low_price) FROM market_bar WHERE trade_date>='2021-01-01';"
echo "SELECT count(*) FROM market_bar WHERE trade_date>='2020-10-09';"
echo "ALTER DATABASE quotes SET default_transaction_read_only=true;"
} |docker exec -i ql-real-history-20261226 psql -X -U press -d quotes -v ON_ERROR_STOP=1 >import.log 2>&1
tail -23 import.log
