set -eo pipefail
cd "$x/test"
export PYTHONDONTWRITEBYTECODE=1
dsn='postgres://postgres@127.0.0.1:57284'
cid=c46bc8cb74565e2ace0bd57eb0aa8414ba74b9fb82656e225961ea2c53dbe85f
test "$(docker port "$cid" 5432)" = 127.0.0.1:57284

docker exec "$cid" createdb -U postgres race
QL_TEST_PG="$dsn/race?sslmode=disable" go test -race -p 2 -count=1 -v -run '^Test(EffectiveLimits|ResearchRollout|ReportOpeningScope|OpeningProof|SharedBatchData|SharedBatchRevision|RetryIntegrity|OpeningRejectionAudit|PreflightPolling|ResearchPoolEcho|PreflightReceiptRevision)$' ./app/backtest/internal/server ./app/mcp/interfaces/transport >"$x/race.raw" 2>&1 || { grep -E '^(FAIL|--- FAIL|WARNING: DATA RACE|# )' "$x/race.raw"|head -12 || true; exit 1; }
grep -E '^(--- PASS|ok[[:space:]]|PASS$)' "$x/race.raw" |tee "$e/race.log"
