#!/usr/bin/env bash
# All four phases are serialized on the isolated PostgreSQL instance.
set -euo pipefail
test "$PWD" = "$EV"
test "$(docker inspect --format '{{.Id}}' "$READ_CONTAINER")" = "$(head -1 "$EV/start.log")"
test "$READ_CONTAINER" = ql-window-v4-20261227
test ! -e groups1
python3 -B pin.py > plan.sha
verdict=0
bash final.sh plan.json "$(cat plan.sha)" groups1 || verdict=$?
test -s groups1/verdict.json
python3 -B audit.py groups1 > audit-main.log
python3 -B -c 'import json;v=json.load(open("groups1/verdict.json"));print(v["status"],v["failures"],v["uncertain"]);assert len(v["groups"])==12'
echo "main exit $verdict" 
python3 -B dual.py dual1 >dual1.log 2>&1
python3 -B audit.py groups1 dual1 >audit.log
python3 -B extend.py >extension.log 2>&1
docker exec "$READ_CONTAINER" createdb -U postgres probe
(
cd sql
python3 -B run_sql.py --root "$ROOT" --out trial1 --rounds 3 >trial1.log 2>&1
python3 -B summarize.py --root "$ROOT" trial1 >trial1/report.json
) || { echo 'SQL trial failed'; verdict=1; }
(
cd opening
python3 -B run_index_first.py --root "$ROOT" --out trial2 --pairs 6 >trial2.log 2>&1
) || { echo 'Opening trial failed'; verdict=1; }
echo "end $verdict"
exit "$verdict"
