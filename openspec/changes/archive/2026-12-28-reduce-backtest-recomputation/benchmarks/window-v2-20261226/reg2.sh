#!/bin/bash
set -eo pipefail
D=$1
server=$(cat "$D/../server")
container=ql-v2-window-20261226
for name in boundregressionbars boundregressionruns boundprebad boundpostmissing boundpostbad boundposttimeout boundrealretry;do
  docker exec "$container" createdb -U press "$name"
done
run_fault() {
  local name=$1
  local fault=$2
  local retry=$3
  MCP_TEST_DSN="$server/$name?sslmode=disable" QL_FREEZE_FAULT="$fault" QL_REPLAY_CASE="$retry" "$D/fault.test" -test.run '^TestResearchRun$' -test.v -test.timeout=180s >"$D/$name.log" 2>&1
}
(
 cd app/backtest/tests
 run_fault boundprebad pre-corrupt "" & a=$!
 run_fault boundpostbad post-corrupt "" & b=$!
 run_fault boundpostmissing post-missing "" & c=$!
 run_fault boundposttimeout post-timeout "" & d=$!
 run_fault boundrealretry "" retry & e=$!
 wait "$a" && wait "$b" && wait "$c" && wait "$d" && wait "$e"
) & faults=$!
python3 -B -m unittest discover -s scripts -p 'test_replay*.py' >"$D/python.log" 2>&1
go test -p 5 -count=1 ./app/backtest/... ./app/mcp/... ./app/formula/... ./app/market/infrastructure/postgres ./pkg/replaymetrics >"$D/regress.log" 2>&1
go vet ./app/backtest/... ./app/mcp/... ./app/formula/... ./app/market/infrastructure/postgres ./pkg/replaymetrics >"$D/vet.log" 2>&1
go vet -tags=integration,replaybench ./app/backtest/tests >>"$D/vet.log" 2>&1
export QL_TEST_PG="$server/boundregressionruns?sslmode=disable"
export COVERAGE_SCAN_TEST_DSN="$server/boundregressionbars?sslmode=disable"
go test -p 1 -race -count=1 -v ./app/backtest/infrastructure/frozen ./pkg/replaymetrics ./app/backtest/infrastructure/marketdata ./app/market/infrastructure/postgres -run '^Test(Window|CacheBudget|ReaderWindow|BoundedGob|SpareIncluded|RecheckCached|PublishChecks|VerifyDigest|Prepared|DaySpool|FrozenMarket|DailyWindow|ObservedReplay|LoadBarsBatch|Observation)' >"$D/race.log" 2>&1
go test -race -tags=integration -count=1 -v ./app/backtest/tests -run '^Test(ReplayWindow|ReplayIndex|ReplayCalendar|ReplayOne)' >"$D/comparison.log" 2>&1
go test -count=1 -tags=replaybench -v ./app/backtest/tests -run '^Test(DailyClose.*|Recomputation.*|ReplayMADigest)$' >"$D/recompute.log" 2>&1
wait "$faults"
echo REGRESSION_OK
