#!/bin/bash
# Keep all arms and measurement code identical. Check for unrelated maintenance before the six groups.
set -euo pipefail
test "$PG4" = ql-bt-approval-v4-20261228
test "$(docker inspect --format '{{.Id}}' "$PG4")" = "$(cat "$E/container.id")"
test ! -e isolated.log
test "$(shasum -a 256 increment.json | cut -d' ' -f1)" = 2d61f713b424cbc0dbb758b68497369115d4e1ac5a0529cf406c860106e1970c
for i in 1 2 3; do
  jobs=$(docker exec "$PG4" psql -XAt -U press -d postgres -v ON_ERROR_STOP=1 -c "SELECT count(*) FROM pg_stat_activity WHERE pid<>pg_backend_pid() AND (backend_type IN ('autovacuum worker','parallel worker') OR backend_type='client backend' AND state='active');")
  date -u
  echo "active $jobs"
  test "$jobs" = 0
  if test "$i" != 3; then sleep 5;fi
done
python3 -B -u trial.py increment isolated >isolated.log 2>&1
rc=0
python3 -B "$T/scripts/replay_history.py" --increment-v4 0630438680f2b79cf29eb7f9d5bbac037af48dd6 increment.json isolated/pairs.jsonl >isolated/verdict.json || rc=$?
echo "replay_history exit $rc"
python3 - <<'PY'
from seal import js
v=js('isolated/verdict.json')
print(v['status'],v['failures'],v['uncertain'])
assert len(v['groups'])==6
PY
