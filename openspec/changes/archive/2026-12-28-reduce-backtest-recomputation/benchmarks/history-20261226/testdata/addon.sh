set -euo pipefail
container=ql-real-history-20261226
python3 - <<'PY'
import hashlib,json
from pathlib import Path
for f,h in json.loads(Path("supplement/dual.json").read_text())['sha256'].items():
 assert hashlib.sha256((Path("supplement")/f).read_bytes()).hexdigest()==h, f
PY
{
cat <<'SQL'
BEGIN READ WRITE;
CREATE TEMP TABLE pool(code varchar PRIMARY KEY, exchange text, born date);
\copy pool FROM STDIN
SQL
cat supplement/dual-stocks.tsv
echo '\.'
echo 'UPDATE security s SET listing_date=p.born FROM pool p WHERE s.stock_code=p.code AND s.exchange=p.exchange;'
echo '\copy market_bar(stock_code,trade_date,open_price,high_price,low_price,close_price,volume,amount) FROM STDIN'
cat supplement/dual-quotes.tsv
echo '\.'
cat <<'SQL'
CREATE TABLE pressure_pool AS SELECT * FROM pool;
ANALYZE pressure_pool;
ANALYZE market_bar;
ANALYZE security;
SELECT count(*) AS rows,count(DISTINCT stock_code) AS stocks,count(*) FILTER(WHERE volume=0) AS halted,count(*) FILTER(WHERE b.trade_date<'2021-01-01') AS prehistory,count(*) FILTER(WHERE b.trade_date<born) AS before_listing FROM market_bar b JOIN pool p ON b.stock_code=p.code WHERE b.trade_date>='2020-10-09';
WITH active AS (SELECT code,count(trade_date) AS n FROM pressure_pool JOIN trading_calendar ON trade_date>=greatest('2020-10-09'::date,born) AND is_open GROUP BY code),
real AS (SELECT stock_code,count(*) AS n FROM market_bar WHERE trade_date>='2020-10-09' GROUP BY stock_code)
SELECT count(*) FILTER(WHERE a.n IS DISTINCT FROM r.n) AS mismatched,count(*) FILTER(WHERE a.n=r.n) expected FROM active a LEFT JOIN real r ON a.code=r.stock_code;
COMMIT;
SHOW transaction_read_only;
SQL
} |docker exec -i "$container" psql -X -U press -d quotes -v ON_ERROR_STOP=1 >addon.log 2>&1 || { tail -12 addon.log;exit 1; }
tail -20 addon.log
docker exec "$container" psql -X -U press -d quotes -Atc "COPY (SELECT b.stock_code,trade_date,period,open_price,high_price,low_price,close_price,volume,amount,adj_factor,data_version FROM market_bar b JOIN pressure_pool p ON b.stock_code=p.code WHERE trade_date>='2020-10-09' ORDER BY stock_code,trade_date) TO STDOUT" | shasum -a 256 >sql.sha
cat sql.sha
