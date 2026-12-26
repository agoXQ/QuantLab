#!/bin/sh
# Standalone disposable database only. Never uses a supplied database connection.
set -eu
cd "$(dirname "$0")/.."
duration=${SECONDS_PER_RUN:-1800}
rounds=${ROUNDS:-3}
id="ql-db-bench-$$"
trap 'docker stop "$id" >/dev/null 2>&1 || true' EXIT
sql() { docker exec -i "$id" psql -XAtq -v ON_ERROR_STOP=1 -U postgres "$@"; }
case ${MODE:-} in off|tables|all|"") ;; *) exit 2 ;; esac
for round in $(seq 1 "$rounds"); do
  for mode in ${MODE:-off tables all}; do
    preload=''
    if [ "$mode" = all ]; then preload=monitor; fi
    docker run ${BENCH_CPU:+--cpuset-cpus=$BENCH_CPU} -d --rm --name "$id" --network none --cpus 1 --memory 768m --tmpfs /var/lib/postgresql/data -e POSTGRES_HOST_AUTH_METHOD=trust ql-postgres:local postgres -c shared_preload_libraries="$preload" >/dev/null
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
    trace=${TRACE_PATH:-$(mktemp)}
    python3 -B load_sample.py "$id" "$mode" "$job" > "$trace"
    cat "$trace"
    wait "$job"
    docker exec "$id" sh -c 'cat /tmp/bench.*' | python3 -B load_sample.py summary "$trace"
    docker stop "$id" >/dev/null
  done
done
