#!/bin/sh
set -eu
password=$(openssl rand -hex 18)
c=$(docker run --rm -d -e POSTGRES_PASSWORD="$password" -e POSTGRES_DB=breadth_stage -p 127.0.0.1::5432 postgres:16-alpine)
trap 'docker stop "$c" >/dev/null' EXIT
sql(){ docker exec -i "$c" psql -XqAt -v ON_ERROR_STOP=1 -U postgres -d breadth_stage "$@"; }
for i in $(seq 1 40);do docker exec "$c" pg_isready -h 127.0.0.1 -U postgres >/dev/null && break;sleep 1;done
sql <app/market/infrastructure/postgres/market_ingest/schema.sql
sql <app/market/infrastructure/postgres/breadth/daily.sql
cat deploy/breadth-input/bootstrap.sql deploy/breadth-input/guard.sql deploy/breadth-input/test_overlap.sql | sql -v target=breadth_stage -v digest=ef275f3ee4fb38c195a950115af0c6dd808221284141c4d093668babe9cc64d9
docker exec "$c" sh -c 'mkdir /tmp/space;chown postgres /tmp/space'
sql <<'SQL'
CREATE TABLESPACE ql_market LOCATION '/tmp/space';
CREATE SCHEMA replay_pack;
CREATE TABLE public.security(stock_code text,exchange text);
INSERT INTO public.security VALUES('600001','SSE'),('000007','SZSE');
INSERT INTO market_ingest.daily_revision(source,dataset,trade_date,field_version,visible_at,row_count,fingerprint)
 VALUES ('daoshare','stk_limit','20250102',1,now(),2,'x');
INSERT INTO market_ingest.daily_revision_row SELECT id,n,c,jsonb_build_object('ts_code',c,'trade_date','20250102','up_limit',11.0,'down_limit',9.0)
 FROM market_ingest.daily_revision CROSS JOIN (values (1,'600001.SH'),(2,'000007.SZ')) t(n,c);
SQL
sql <scripts/market-data/levels.sql
port=$(docker port "$c" 5432/tcp |cut -d: -f2)
QL_LEVELS_DSN="postgres://postgres:$password@127.0.0.1:$port/breadth_stage?sslmode=disable" go test -count=1 -run TestFrozenLevels -v ./app/market/infrastructure/postgres
echo CHECKED
