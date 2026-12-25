#!/bin/sh
set -eu
container=${QL_PG_TEST:?use isolated.sh}
sql() { docker exec -i "$container" psql -U postgres -XAtq -v ON_ERROR_STOP=1; }
test "$(echo "select count(*) from pg_proc where proname='ql_events'" | sql)" = 1 || { echo 'FAIL: no slow event stream'; exit 1; }
start=$(echo "select (e::json->>1)::bigint from ql_events(0) e" | sql | tail -1)
sql <<'SQL'
SET compute_query_id=on;
PREPARE q(text) AS SELECT pg_sleep(1.01), length($1);
EXECUTE q('PRIVATE_marker'); /* PRIVATE_comment */
SELECT pg_sleep(0.01);
BEGIN;
DECLARE c CURSOR FOR SELECT 42;
SELECT pg_sleep(0.52);
FETCH c;
SELECT pg_sleep(0.52);
CLOSE c;
COMMIT;
SET ROLE ql_monitor;
SELECT pg_sleep(1.01);
RESET ROLE;
SQL
echo "select * from ql_events($start)" | sql | python3 -c 'import sys,json
data=sys.stdin.read()
assert "PRIVATE" not in data
events=[json.loads(x) for x in data.splitlines()]
assert len(events)==2 and events[0][4]>=1000000 and events[-1][4]==0,events'
echo "select has_function_privilege('public','ql_events(bigint)','execute')" |sql |grep -qx f
