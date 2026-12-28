#!/bin/bash
set -euo pipefail
test "$PG4" = ql-bt-approval-v4-20261228
test "$(docker inspect --format '{{.Id}}' "$PG4")" = "$(cat "$E/container.id")"
# Predeclared final 10 pairs under the identical extended plan, for the repeat's cold RSS breach.
test ! -e rsscheck.log
sleep 75
for i in 1 2 3;do
  n=$(docker exec "$PG4" psql -XAt -U press -d postgres -v ON_ERROR_STOP=1 -c "SELECT count(*) FROM pg_stat_activity WHERE pid<>pg_backend_pid() AND (backend_type IN ('autovacuum worker','parallel worker') OR backend_type='client backend' AND state='active');")
  date -u
  echo "active $n"
  test "$n" = 0
  if test "$i" != 3;then sleep 5;fi
done
python3 -B -u trial.py follow1 rsscheck ordinary/cold >rsscheck.log 2>&1
python3 -B - <<'PY'
from extend import *
key='ordinary/cold'
result=check_follow('rsscheck',key,10,js('isolated/verdict.json')['groups'][key],origin='isolated')
save('rsscheck/review.json',result)
PY
