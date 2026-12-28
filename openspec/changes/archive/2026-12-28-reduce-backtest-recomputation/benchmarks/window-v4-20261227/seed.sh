#!/bin/bash
set -euo pipefail
[[ "$READ_CONTAINER" == ql-window-v4-* ]]
umask 077
export POSTGRES_PASSWORD="$(python3 -B -c 'import secrets; print(secrets.token_hex(16))')"
docker run -d --name "$READ_CONTAINER" --pull=never --cpus=4 --memory=4g --memory-swap=4g --shm-size=768m -p 127.0.0.1::5432 -e POSTGRES_PASSWORD postgres:16 -c shared_buffers=512MB -c work_mem=32MB
port=$(docker port "$READ_CONTAINER" 5432 |cut -d: -f2)
printf '%s' "postgres://postgres:$POSTGRES_PASSWORD@127.0.0.1:$port" >"$TEMPROOT/pg"
until docker exec "$READ_CONTAINER" pg_isready -h 127.0.0.1 -U postgres -q; do sleep 1; done
docker exec "$READ_CONTAINER" createdb -U postgres v3day
docker exec -i "$READ_CONTAINER" psql -U postgres -d v3day -v ON_ERROR_STOP=1 -v db=v3day -v sort1=trade_date -v sort2=stock_code < "$V3/seed.sql" > seed.log
tail -14 seed.log
docker exec "$READ_CONTAINER" createdb -U postgres v3bench
docker exec -i "$READ_CONTAINER" psql -U postgres -d v3bench -v ON_ERROR_STOP=1 -v db=v3bench -v sort1=stock_code -v sort2=trade_date < "$V3/seed.sql" > seed-stock.log
tail -10 seed-stock.log
