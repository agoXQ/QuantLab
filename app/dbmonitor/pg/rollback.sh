#!/bin/sh
# Exercise replacement on a brand-new throwaway PGDATA with no network.
set -eu
cd "$(dirname "$0")/.."
id=ql-monitor-revert-$$
vol=$(docker volume create)
cleanup() {
  docker stop "$id" >/dev/null 2>&1 || true
  docker volume rm "$vol" >/dev/null
}
trap cleanup EXIT
start() {
  docker run --rm --network none --name "$id" -d -e POSTGRES_HOST_AUTH_METHOD=trust -v "$vol:/var/lib/postgresql/data" "$@" >/dev/null
  for i in $(seq 1 30); do
    if docker exec "$id" pg_isready -h 127.0.0.1 -U postgres >/dev/null; then return; fi
    sleep 1
  done
  exit 1
}
sql() { docker exec -i "$id" psql -U postgres -XAtq -v ON_ERROR_STOP=1 "$@"; }
start postgres:16-alpine
sql -c 'create table fixture as select 123 as marker;create role ql_monitor login'
docker stop "$id" >/dev/null
start ql-postgres:local postgres -c shared_preload_libraries=pg_stat_statements,monitor
sql -c 'create extension pg_stat_statements' -f - <pg/install.sql
sql -c 'select pg_sleep(1.01) from fixture'
test "$(sql -c 'select count(*) from ql_events(0)')" = 2
test "$(sql -c 'select count(*)>0 from pg_stat_statements')" = t
sql -c 'drop function public.ql_events(bigint);drop extension pg_stat_statements'
docker stop "$id" >/dev/null
start postgres:16-alpine
test "$(sql -c 'select marker from fixture')" = 123
test "$(sql -c "select to_regprocedure('public.ql_events(bigint)') is null")" = t
echo 'PASS original image, hook chain, rollback, data preserved'
