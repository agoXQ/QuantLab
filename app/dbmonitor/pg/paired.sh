#!/bin/sh
# Same-host matched controls. Each mode gets its own new, one-CPU PG instance.
set -eu
cd "$(dirname "$0")/.."
logs=$(mktemp -d)
echo "Logs $logs"
for round in $(seq 1 "${ROUNDS:-3}"); do
  pids=''
  offset=0
  for mode in off tables all; do
    # Optional distinct CPUs. Rotate roles to avoid a permanent fast/slow core bias.
    cpu=''
    if [ -n "${FIRST_CPU:-}" ]; then cpu=$((FIRST_CPU+(round-1+offset)%3)); fi
    offset=$((offset+1))
    echo "round $round $mode cpu ${cpu:-unbound}"
    BENCH_CPU="$cpu" TRACE_PATH="$logs/$round-$mode.trace" MODE="$mode" ROUNDS=1 sh pg/load.sh >"$logs/$round-$mode" 2>&1 &
    pids="$pids $!"
  done
  failed=0
  for pid in $pids; do wait "$pid" || failed=1; done
  test "$failed" = 0
  echo "Round $round"
  for mode in off tables all; do
    echo "$mode"
    grep -E '^number of failed|^tps |^p95_us' "$logs/$round-$mode"
  done
done
