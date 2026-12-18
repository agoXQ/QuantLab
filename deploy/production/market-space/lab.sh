#!/bin/sh
set -eu
dir=deploy/production/market-space
password=$(openssl rand -hex 20)
c=$(docker run -d --rm --tmpfs /ql-market:rw,size=512m -p 127.0.0.1::5432 -e POSTGRES_PASSWORD="$password" -e POSTGRES_DB=ql_disk_lab postgres:16-alpine)
trap 'docker stop "$c" >/dev/null' EXIT
sql(){ docker exec -i "$c" psql -XqAt -v ON_ERROR_STOP=1 -U postgres -d ql_disk_lab "$@"; }
for i in $(seq 1 45);do docker exec "$c" pg_isready -h 127.0.0.1 -U postgres >/dev/null && break;sleep 1;done
guard=$(python3 "$dir/guard.py"|sed -n '/test .*PG_VERSION/,/exec docker-entrypoint/p'|sed 's/\$\$/\$/g;/exec docker-entrypoint/d')
if docker exec "$c" sh -ec "$guard" 2>/dev/null; then exit 1;fi
docker exec "$c" sh -ec 'mkdir /ql-market/space;chown postgres:postgres /ql-market/space;chmod 700 /ql-market/space;echo wrong >/ql-market/identity'
if docker exec "$c" sh -ec "$guard" 2>/dev/null;then exit 1;fi
docker exec "$c" sh -ec 'echo f7733b5a-2374-44ec-acc0-22eb0181085f >/ql-market/identity'
docker exec "$c" sh -ec "$guard"
sql <<'SQL'
CREATE TABLESPACE ql_market LOCATION '/ql-market/space';
CREATE SCHEMA market_ingest;
CREATE TABLE market_ingest.daily_revision_row(revision_id bigint, ordinal int,object_code text,payload jsonb,primary key(revision_id,ordinal));
CREATE INDEX idx_daily_revision_row_object ON market_ingest.daily_revision_row(object_code);
CREATE INDEX idx_daily_revision_row_code ON market_ingest.daily_revision_row(ordinal);
INSERT INTO market_ingest.daily_revision_row SELECT i,1,i::text,jsonb_build_object('value',md5(i::text)) FROM generate_series(1,250000)i;
CREATE TABLE market_bar(stock_code text,trade_date date,period text,open_price numeric,high_price numeric,low_price numeric,close_price numeric,volume bigint,amount numeric,adj_factor numeric,data_version text);
INSERT INTO market_bar SELECT lpad(i::text,6,'0'),'2020-01-01'::date+d,'day',1,2,1,1,200,200,null,'tushare-daily-raw-v1' FROM generate_series(1,1200)i CROSS JOIN generate_series(0,241)d;
SQL
sql -v reverse=false <"$dir/move.sql"
sql <"$dir/pack.sql"
test "$(sql -c 'select count(*) from replay_pack.bars')" = 1200
sql -c "insert into market_bar values('000001','2026-01-01','day',1,2,1,1,200,200,null,'tushare-daily-raw-v1')"
test "$(sql -c 'select count(*) from replay_pack.dirty')" = 0
port=$(docker port "$c" 5432/tcp |cut -d: -f2)
PACK_TEST_DSN="postgres://postgres:$password@127.0.0.1:$port/ql_disk_lab?sslmode=disable" go test -count=1 -run '^TestPackProof$' -v ./app/market/infrastructure/postgres
sql -c "update market_bar set close_price=1.5 where stock_code='000001'"
test "$(sql -c 'select count(*) from replay_pack.dirty')" = 1
sql -v reverse=true <"$dir/move.sql"
test "$(sql -c 'select count(*) from market_ingest.daily_revision_row')" = 250000
echo LAB_PASS
