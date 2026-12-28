#!/bin/bash
set -euo pipefail
export READ_PG="$(cat "$X/pg")"
test "$PG4" = ql-bt-prodcheck-g2-20261228
test "$(docker inspect --format '{{.Id}}' "$PG4")" = "$(cat "$E/container.id")"
cd "$T"
mkdir -p "$X/fault"
bash "$E/regress.sh" feature
D="$E/tdd/extended"
mkdir "$D"
unset MCP_TEST_DSN QL_TEST_PG COVERAGE_SCAN_TEST_DSN BACKTEST_TEST_DSN REPLAY_TEST_DSN
for i in full coldstore adapter daily replay ack claim; do docker exec "$PG4" createdb -U press "proof_$i"; done
python3 -B deploy/production/mcp/test_release.py >"$D/routes.log" 2>&1
COVERAGE_SCAN_TEST_DSN="$READ_PG/proof_coldstore?sslmode=disable" QL_TEST_PG="$READ_PG/proof_full?sslmode=disable" go test -race -count=1 -v ./app/backtest/infrastructure/frozen >"$D/frozen.log" 2>&1
QL_TEST_PG="$READ_PG/proof_adapter?sslmode=disable" COVERAGE_SCAN_TEST_DSN="$READ_PG/proof_daily?sslmode=disable" REPLAY_TEST_DSN="$READ_PG/proof_replay?sslmode=disable" go test -p 1 -race -count=1 -timeout 180s -v ./app/backtest/internal/svc ./app/backtest/internal/server ./app/backtest/infrastructure/frozen ./app/market/infrastructure/postgres ./app/mcp/interfaces/transport ./pkg/replaymetrics -run '^Test(PreviewDailyFrontier|VerifiedHistorySQL|Shared.*|Prepared.*|SlotDeadline.*|DaySpool.*|FrozenMarket|Coverage(Source|Compatibility|CodeSets)|PreviewDelivery.*|PreviewAcknowledgement.*|Retry.*|OriginalVersionRetry|Compact.*|Preflight.*|ScheduleSignedPreflight|SixBatchItemsQueue|WarmupGroups|Observation)$' >"$D/scenario.log" 2>&1
MCP_TEST_DSN="$READ_PG/proof_ack?sslmode=disable" go test -race -count=1 -v -tags=integration ./app/mcp/interfaces/transport -run '^TestPreviewActivation$' >"$D/activation.log" 2>&1
BACKTEST_TEST_DSN="$READ_PG/proof_claim?sslmode=disable" go test -race -count=1 -v -tags=integration ./app/backtest/tests -run '^TestDecisionPostgresClaim$' >"$D/claim.log" 2>&1
go test -race -count=1 -v ./app/backtest/application/backtest ./pkg/replaymetrics -run '^Test(ReplayWindow|Window|PrivateWindow)' >"$D/runner.log" 2>&1
QUANTLAB_MA_FULL=1 go test -count=1 -v ./app/backtest/tests -run '^TestDailyCloseV2Trading$' >"$D/ma.log" 2>&1
grep -c '^--- PASS:' "$D"/*.log
if grep -E '^--- (SKIP|FAIL):' "$D"/*.log;then exit 1;fi
echo "EXTENDED OK"
