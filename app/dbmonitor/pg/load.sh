#!/bin/sh
# Standalone disposable database only. Never uses a supplied database connection.
set -eu
cd "$(dirname "$0")/.."
duration=${SECONDS_PER_RUN:-1800}
rounds=${ROUNDS:-3}
id="ql-db-bench-$$"
trap 'docker stop "$id" >/dev/null 2>&1 || true' EXIT
sql() { docker exec -i "$id" psql -XAtq -v ON_ERROR_STOP=1 -U postgres "$@"; }
for round in $(seq 1 "$rounds"); do
  for mode in off tables all; do
    preload=''
    if [ "$mode" = all ]; then preload=monitor; fi
    docker run -d --rm --name "$id" --network none --cpus 1 --memory 768m --tmpfs /var/lib/postgresql/data -e POSTGRES_HOST_AUTH_METHOD=trust ql-postgres:local postgres -c shared_preload_libraries="$preload" >/dev/null
    for i in $(seq 1 30); do
      if docker exec "$id" pg_isready -h 127.0.0.1 -U postgres >/dev/null; then break; fi
      sleep 1
    done
    sql -c 'create role ql_monitor login'
    if [ "$mode" = all ]; then sql < pg/install.sql; fi
    docker exec "$id" pgbench -U postgres -i -s 1 postgres
    sql <<'SQL'
DO $$ BEGIN FOR i IN 1..996 LOOP EXECUTE format('create table t%s(x int)',i); END LOOP; END $$;
SQL
    docker exec "$id" pgbench -U postgres --random-seed=7 -T 5 -c 2 -j 1 -N postgres >/dev/null
    echo "round $round mode $mode"
    test "$(sql -c 'select count(*) from pg_stat_user_tables')" = 1000
    docker exec "$id" pgbench -U postgres --random-seed=7 -T "$duration" -c 2 -j 1 -R 100 -N -l --log-prefix=/tmp/bench postgres &
    job=$!
    started=$(date +%s)
    next=0
    while kill -0 "$job" 2>/dev/null; do
      elapsed=$(( $(date +%s)-started ))
      if [ "$mode" != off ] && [ "$elapsed" -ge "$next" ]; then
        python3 -B -c "import monitor;print(monitor.snapshot($next%300==0))" | docker exec -i "$id" psql -U ql_monitor -d postgres -XAtq -v ON_ERROR_STOP=1 >/dev/null
      fi
      if [ "$mode" = all ]; then
        sql -c 'select * from ql_events(0)' | tail -1
      fi
      if [ "$elapsed" -ge "$next" ]; then
        next=$((next+60))
        docker stats "$id" --no-stream --format '{{.CPUPerc}} {{.MemUsage}}'
        sql -c "select wal_bytes,(select count(*) from pg_locks where not granted) from pg_stat_wal"
      fi
      remaining=$(( 5 - ($(date +%s)-started-elapsed) ))
      if [ "$remaining" -gt 0 ]; then sleep "$remaining"; fi
    done
    wait "$job"
    docker exec "$id" sh -c 'cat /tmp/bench.*' | python3 -c 'import sys,statistics; v=[float(x.split()[2]) for x in sys.stdin]; print("p95_us",statistics.quantiles(v,n=100)[94])'
    docker stop "$id" >/dev/null
  done
done
