#!/bin/sh
set -eu
python -B -m unittest test_reconcile test_incremental test_history_audit
password=$(openssl rand -hex 20)
cid=$(docker run --rm -d -e POSTGRES_DB=reconcile_test -e POSTGRES_PASSWORD="$password" -p 127.0.0.1::5432 postgres:16-alpine)
trap 'docker stop "$cid" >/dev/null' EXIT
port=$(docker port "$cid" 5432/tcp |cut -d: -f2)
for i in $(seq 1 40); do
 if docker exec "$cid" pg_isready -h 127.0.0.1 -U postgres >/dev/null; then break;fi
 sleep 1
done
DSN="postgres://postgres:$password@127.0.0.1:$port/reconcile_test?sslmode=disable" python -B reconcile_pg.py
