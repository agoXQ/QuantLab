#!/bin/sh
# This creates a fresh disposable PG16 server with no published TCP port.
set -eu
cd "$(dirname "$0")/.."
export QL_PG_TEST="ql-monitor-fixture-$$"
docker build -t ql-postgres:local pg
docker run --rm -d --network none --tmpfs /var/lib/postgresql/data --name "$QL_PG_TEST" -e POSTGRES_HOST_AUTH_METHOD=trust ql-postgres:local postgres -c shared_preload_libraries=monitor
trap 'docker stop "$QL_PG_TEST" >/dev/null' EXIT
for i in $(seq 1 30); do
  if docker exec "$QL_PG_TEST" pg_isready -h 127.0.0.1 -U postgres >/dev/null; then break; fi
  sleep 1
done
docker exec -i "$QL_PG_TEST" psql -U postgres -v ON_ERROR_STOP=1 -c 'create role ql_monitor login' -f - <pg/install.sql
sh pg/test.sh
python3 -B -m unittest
# Force both the in-stack and large-copy paths on the same private server.
docker exec -i "$QL_PG_TEST" psql -U postgres -XAtq -v ON_ERROR_STOP=1 <<'SQL' >/dev/null
SELECT 'SELECT pg_sleep(1.01)' FROM generate_series(1,9) \gexec
DO $$
DECLARE n bigint;
BEGIN
  SELECT max((e::json->>1)::bigint) INTO n FROM ql_events(0) e;
  IF n < 9 OR (SELECT count(*) FROM ql_events(n-9)) <> 10
     OR (SELECT count(*) FROM ql_events(n-8)) <> 9
     OR (SELECT count(*) FROM ql_events(n)) <> 1
     OR (SELECT count(*) FROM ql_events(n+1)) <> n+1 THEN
    RAISE EXCEPTION 'incorrect slow-event batch or watermark';
  END IF;
END $$;
SQL
