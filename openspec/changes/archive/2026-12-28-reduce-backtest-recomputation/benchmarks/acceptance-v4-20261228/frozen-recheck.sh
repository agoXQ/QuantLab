#!/bin/bash
set -euo pipefail
test "$PG4" = ql-bt-approval-v4-20261228
test "$(docker inspect --format '{{.Id}}' "$PG4")" = "$(cat "$E/container.id")"
cd "$T"
D="$E/tdd/extended"
for i in frozen store; do docker exec "$PG4" createdb -U press "proof_${i}2"; done
export READ_PG="$(cat "$X/pg")"
COVERAGE_SCAN_TEST_DSN="$READ_PG/proof_frozen2?sslmode=disable" QL_TEST_PG="$READ_PG/proof_store2?sslmode=disable" go test -race -count=1 -v ./app/backtest/infrastructure/frozen >"$D/frozen2.log" 2>&1
grep -c '^--- PASS:' "$D"/*.log
if grep -E '^--- (SKIP|FAIL):' "$D"/{activation,claim,frozen2,ma,routes,runner,scenario}.log;then exit 1;fi
echo "EXTENDED OK"
