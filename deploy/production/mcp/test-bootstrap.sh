#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")"
tmp=$(mktemp -d)
db=$(docker run --rm -d -e POSTGRES_USER=quantlab -e POSTGRES_PASSWORD="$(openssl rand -hex 24)" postgres:16-alpine)
trap 'docker stop "$db" >/dev/null; rm -rf "$tmp"' EXIT
for i in {1..60}; do
    docker exec "$db" pg_isready -h 127.0.0.1 -U quantlab >/dev/null && break
    sleep 1
done
pg() { docker exec -i "$db" psql -XAtq -v ON_ERROR_STOP=1 -U quantlab -d "$1"; }
echo 'CREATE DATABASE quantlab_strategy; CREATE DATABASE quantlab_backtest;' | pg quantlab
for file in ../../../app/backtest/migrations/000[12]*sql; do pg quantlab_backtest < "$file"; done
cp certs.sh strategy.sql ../../../app/mcp/infrastructure/oauth/schema.sql ../../../app/backtest/migrations/0003_mcp.sql \
    ../../../app/backtest/migrations/0006_preflight_delivery.sql "$tmp"
sed -e "s|^dir=.*|dir=$tmp/test|" -e "s/quantlab-production-postgresql-1/$db/" -e '/^chgrp /d' bootstrap.sh > "$tmp/bootstrap.sh"
if grep -q 'quantlab-production-postgresql-1\|^dir=/etc' "$tmp/bootstrap.sh"; then exit 1; fi
bash "$tmp/bootstrap.sh"
if bash "$tmp/bootstrap.sh"; then exit 1; fi
pass=$(sed -n 's/^MCP_DB_DSN=postgres:\/\/ql_mcp:\([^@]*\)@.*/\1/p' "$tmp/test/mcp.env")
test -n "$pass"
export PGPASSWORD="$pass"
docker exec -e PGPASSWORD "$db" psql -h 127.0.0.1 -U ql_mcp -d quantlab_mcp -v ON_ERROR_STOP=1 -c 'select count(*) from mcp.grants'
echo "select 1 from strategy_command_receipt limit 0" | pg quantlab_strategy
echo "select 1 from backtest_dispatch limit 0" | pg quantlab_backtest
echo "select delivery from backtest_preflight limit 0" | pg quantlab_backtest
echo "bootstrap passed"
