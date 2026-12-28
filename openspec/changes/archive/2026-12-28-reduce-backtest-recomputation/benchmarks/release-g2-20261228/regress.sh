#!/usr/bin/env bash
# Run from the candidate checkout on an exclusive, disposable PG16 instance.
set -euo pipefail
D=$(cd "$(dirname "$0")" && pwd)/tdd
: "${READ_PG:?dedicated local PG URI required}" "${READ_CONTAINER:?dedicated PG name required}"
case "$READ_PG" in postgres://press:*@127.0.0.1:*) ;; *) exit 2 ;; esac
[[ "$READ_CONTAINER" == ql-bt-prodcheck-g2-20261228 ]] || exit 2
test "$(docker inspect --format '{{.Id}}' "$READ_CONTAINER")" = "$(head -1 "$E/container.id")"
tag=${1:-reg1}
mkdir "$D/$tag"
D="$D/$tag"
unset QL_TEST_PG COVERAGE_SCAN_TEST_DSN MCP_TEST_DSN QL_REPLAY_CASE QL_FREEZE_FAULT
go test -p 5 -count=1 ./app/backtest/... ./app/mcp/... ./app/formula/... ./app/market/infrastructure/postgres ./app/market/domain/marketbar ./pkg/replaymetrics >"$D/suite.log" 2>&1
go vet ./app/backtest/... ./app/mcp/... ./app/formula/... ./app/market/infrastructure/postgres ./app/market/domain/marketbar ./pkg/replaymetrics >"$D/vet.log" 2>&1
go vet -tags=integration,replaybench ./app/backtest/tests >>"$D/vet.log" 2>&1
python3 -B -m unittest discover -s scripts -p 'test_replay*.py' >"$D/python.log" 2>&1
echo "Suite, static checks, Python OK"
for name in source adapter prebad postbad postmissing posttimeout realretry revisions batchlife concurrentlife; do
  docker exec "$READ_CONTAINER" createdb -U press "${tag}_$name"
done
export QL_TEST_PG="$READ_PG/${tag}_adapter?sslmode=disable" COVERAGE_SCAN_TEST_DSN="$READ_PG/${tag}_source?sslmode=disable"
go test -p 1 -race -count=1 -v ./app/backtest/infrastructure/frozen ./pkg/replaymetrics ./app/backtest/infrastructure/marketdata ./app/market/infrastructure/postgres ./app/backtest/internal/server -run '^Test(Segment|Window|ReplayWindow|PrivateWindow|CacheBudget|ReaderWindow|BoundedGob|SpareIncluded|RecheckCached|PublishChecks|VerifyDigest|Prepared|DaySpool|FrozenMarket|DailyWindow|ObservedReplay|LoadBarsBatch|Observation|ReadPartition|RawDaily|Coverage(Packed|Sizes|Raw|Cursor|Partial|OneReducer|CodeSets|Compatibility)|BatchedPreview|SharedBatch|SharedSource|CompactRelease|Retry|OriginalVersionRetry|Clip|StagedFile|OverlappingMarket)' >"$D/race.log" 2>&1
echo "race OK"
for leg in batchlife concurrentlife; do
  pattern=TestWindowBatchIsolation
  if [ "$leg" = concurrentlife ]; then pattern=TestWindowConcurrentCancellation; fi
  MCP_TEST_DSN="$READ_PG/${tag}_${leg}?sslmode=disable" go test -race -count=1 -tags=integration,replaybench -v ./app/backtest/tests -run "^${pattern}$" >"$D/$leg.log" 2>&1
  grep -q "^--- PASS: $pattern" "$D/$leg.log"
done
go test -race -tags=integration -count=1 -v ./app/backtest/tests -run '^Test(ReadPathTradingTrace|RecomputationTrace|ReplayWindow|ReplayIndex|ReplayCalendar|ReplayOne)' >"$D/integration.log" 2>&1
go test -count=1 -tags=replaybench -v ./app/backtest/tests -run '^Test(DailyClose.*|Recomputation.*|ReplayMADigest)$' >"$D/strategy.log" 2>&1
echo "trade trace OK"
unit=$X/fault
go test -c -tags=integration -o "$unit/fault.test" ./app/backtest/tests
cd app/backtest/tests
run_fault() {
  MCP_TEST_DSN="$READ_PG/${tag}_$1?sslmode=disable" QL_FREEZE_FAULT="$2" QL_REPLAY_CASE="$3" "$unit/fault.test" -test.run '^TestResearchRun$' -test.v -test.timeout=180s >"$D/$1.log" 2>&1
  grep -q '^--- PASS: TestResearchRun' "$D/$1.log"
}
run_fault prebad pre-corrupt ""
run_fault postbad post-corrupt ""
run_fault postmissing post-missing ""
run_fault posttimeout post-timeout ""
run_fault realretry "" retry
run_fault revisions "" revisions
grep -c '^--- PASS:' "$D"/*.log
if grep '^--- SKIP:' "$D"/*.log; then exit 1; fi
echo REGRESSION_OK
