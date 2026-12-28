#!/bin/bash
set -euo pipefail
test "$PWD" = "$E"
candidate=3172430f9b3f262324af8fe918dd8daffcce5bc0
test "$(shasum -a 256 v2/formal-v2.jsonl | cut -d' ' -f1)" = 1c93f31accf13bf6e0dd33294634624d129be7390abccfe45b603689b6db9993
for phase in formal increment; do
  if test "$phase" = increment;then
    # Allow asynchronous maintenance on finished batch jobs to settle before running a separate study.
    sleep 90
    for j in 1 2 3; do
      test "$(docker inspect --format '{{.Id}}' "$PG4")" = "$(cat container.id)"
      n=$(docker exec "$PG4" psql -XAt -U press -d postgres -v ON_ERROR_STOP=1 -c "SELECT count(*) FROM pg_stat_activity WHERE pid<>pg_backend_pid() AND (backend_type IN ('autovacuum worker','parallel worker') OR backend_type='client backend' AND state='active');")
      date; echo "active workers $n"; test "$n" = 0
      if test "$j" != 3;then sleep 5;fi
    done
  fi
  test ! -e "$phase.log"
  python3 -B -u trial.py "$phase" "$phase" > "$phase.log" 2>&1
  grep -q " COMPLETE $phase$" "$phase.log"
  files=("$phase/pairs.jsonl")
  if [[ "$phase" = formal ]];then files+=(v2/formal-v2.jsonl);fi
  rc=0
  python3 -B "$T/scripts/replay_history.py" "--$phase-v4" "$candidate" "$phase.json" "${files[@]}" >"$phase/verdict.json" || rc=$?
  python3 -B - "$phase" "$rc" <<'PY'
import json,sys
phase=sys.argv[1]
r=json.load(open(phase+'/verdict.json'))
print(phase,'exit',sys.argv[2],r['status'],r['failures'],r.get('uncertain'))
assert len(r['groups'])==(8 if phase=='formal' else 6)
PY
done
