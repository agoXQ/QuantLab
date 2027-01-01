set -eo pipefail
cd "$x/test"
export PYTHONDONTWRITEBYTECODE=1
dsn='postgres://postgres@127.0.0.1:56299'
cid=48ad598e2f252b67d36da1cd565b60ed0dcfb30e1626488f2ee419a49876474f
test "$(docker port "$cid" 5432)" = 127.0.0.1:56299

for db in trend oauth control transport recon; do docker exec "$cid" createdb -U postgres "$db"; done
function run_suite_ql {
 local name=$1
 shift
 echo "start $name"
 if "$@" > "$x/$name.raw" 2>&1; then
 grep -E '^(--- (PASS|SKIP|FAIL): |ok[[:space:]]|PASS$|FAIL|Ran [0-9]+ tests|OK$)' "$x/$name.raw" > "$e/$name.log" || true
 echo "$name pass $(grep -c '^--- PASS' "$e/$name.log")"
 else
 grep -E '^(--- FAIL|FAIL|panic|fatal|# |ERROR)' "$x/$name.raw" |head -18 || true
 echo "$name failed"
 failed=1
 fi
}
failed=0
run_suite_ql server env QL_TEST_PG="$dsn/server?sslmode=disable" go test -v -timeout 10m -count=1 ./app/backtest/internal/server
run_suite_ql svc env QL_TEST_PG="$dsn/svc?sslmode=disable" FORWARD_TEST_DSN="$dsn/svc?sslmode=disable" REPLAY_TEST_DSN="$dsn/replay?sslmode=disable" go test -v -count=1 -run '^(TestForward|TestDirectFrozenFilter|TestFrozenLegacyVenue|TestSupplement|TestVerifiedHistorySQL|TestReplayFrontier|TestFiniteHalt|TestFilterHalt)' ./app/backtest/internal/svc
run_suite_ql forward env FORWARD_TEST_DSN="$dsn/forward?sslmode=disable" go test -v -count=1 ./app/backtest/application/forward
run_suite_ql gateway env FORWARD_TEST_DSN="$dsn/gateway?sslmode=disable" TREND_TEST_DSN="$dsn/trend?sslmode=disable" go test -v -count=1 -run '^(TestForward|TestTrend)' ./app/gateway/interfaces/handler ./app/backtest/infrastructure/marketdata ./app/backtest/internal/logic
run_suite_ql market env COVERAGE_SCAN_TEST_DSN="$dsn/market?sslmode=disable" QL_TEST_PG="$dsn/market?sslmode=disable" go test -v -count=1 ./app/market/infrastructure/postgres
run_suite_ql research env MCP_TEST_DSN="$dsn/mcp?sslmode=disable" go test -tags integration -v -count=1 -run '^(TestResearch|TestReleaseUnusedPreview)' ./app/backtest/tests
for pkg in interfaces/transport infrastructure/oauth interfaces/control; do
 name=${pkg##*/}
 run_suite_ql "$name" env MCP_TEST_DSN="$dsn/$name?sslmode=disable" go test -tags integration -v -count=1 ./app/mcp/$pkg
done
cd scripts/market-data
run_suite_ql python python3 -B -m unittest test_reconcile test_incremental test_history_audit
run_suite_ql reconcile env DSN="$dsn/recon?sslmode=disable" python3 -B reconcile_pg.py
exit "$failed"
