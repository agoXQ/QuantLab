#!/bin/bash
set -eu
container=ql-v2-window-20261226
sample() {
  while :; do
    docker exec "$container" sh -c '
      cd /sys/fs/cgroup
      printf "%s %s %s %s %s\n" "$(date +%s%N)" "$(awk "/^usage_usec / {print \$2}" cpu.stat)" "$(cat memory.current)" "$(awk "/^anon / {print \$2}" memory.stat)" "$(awk "/^file / {print \$2}" memory.stat)"'
    sleep 1
  done
}
run() {
  name=$1
  variant=$2
  caseName=$3
  order=$4
  without=$5
  echo "$name $variant $caseName $order $without"
  sample >"$name.pg" & sampler=$!
  sleep 1.2
  status=0
  REPLAY_BENCH_WITHOUT="$without" VARIANT="$variant" bash launch.sh "$name" candidate 5000 2021-01-01 2025-12-31 "$caseName" 1 "$order" > "$name.stdout" 2>&1 || status=$?
  sleep 1.3
  kill "$sampler" 2>/dev/null || true
  wait "$sampler" 2>/dev/null || true
  docker exec "$container" psql -U press -d "$name" -Atc "SELECT datname, temp_files, temp_bytes, deadlocks FROM pg_stat_database WHERE datname IN ('$name','quotes') ORDER BY datname" > "$name.db"
  test "$status" = 0
  test -s "$name.pg"
}
run baseweb ref ordinary 1 ''
run bestweb final ordinary 2 ''
run norankopt final ordinary 2 'daily'
run rebase ref batch 1 ''
run best final batch 2 ''
run nohash final batch 2 'digest'
run noindex final batch 2 'index'
run noreuse final batch 2 'carry'
run nodecode final batch 2 'decode'

