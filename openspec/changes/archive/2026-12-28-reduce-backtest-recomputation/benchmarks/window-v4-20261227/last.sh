#!/usr/bin/env bash
set -euo pipefail
cd "$ROOT"
test "$READ_CONTAINER" = ql-window-v4-20261227
test "$(docker inspect --format '{{.Id}}' "$READ_CONTAINER")" = "$(head -1 "$EV/start.log")"
D="$EV/tdd/reg2"
mkdir "$TEMPROOT/regression"
TMPDIR="$TEMPROOT/regression" bash "$EV/regress.sh" reg2
for db in claimall frozenall coverageall;do
    docker exec "$READ_CONTAINER" createdb -U postgres "reg2_$db"
done
QL_TEST_PG="$READ_PG/reg2_frozenall?sslmode=disable" COVERAGE_SCAN_TEST_DSN="$READ_PG/reg2_coverageall?sslmode=disable" go test -race -count=1 -v ./app/backtest/infrastructure/frozen >"$D/frozenall.log" 2>&1
BACKTEST_TEST_DSN="$READ_PG/reg2_claimall?sslmode=disable" go test -race -count=1 -tags=integration -v ./app/backtest/tests -run '^TestDecisionPostgresClaim$' >"$D/claim.log" 2>&1
go test -race -count=1 -v ./app/backtest/application/backtest ./pkg/replaymetrics -run '^Test(ReplayWindow|Window|PrivateWindow)' >"$D/runner.log" 2>&1
for name in frozenall runner claim;do
    grep -c '^--- PASS:' "$D/$name.log"
    if grep -q '^--- SKIP:' "$D/$name.log";then exit 1;fi
done
echo "FINAL REGRESSION OK"
