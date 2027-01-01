set -eo pipefail
cd "$x/test"
export PYTHONDONTWRITEBYTECODE=1
dsn='postgres://postgres@127.0.0.1:57284'
cid=c46bc8cb74565e2ace0bd57eb0aa8414ba74b9fb82656e225961ea2c53dbe85f
test "$(docker port "$cid" 5432)" = 127.0.0.1:57284

for db in syncfixture sidebar scale; do docker exec "$cid" createdb -U postgres "$db"; done
MARKET_SYNC_TEST_DSN="$dsn/syncfixture?sslmode=disable" SIDEBAR_TEST_DSN="$dsn/sidebar?sslmode=disable" go test -count=1 -v -run '^Test(DailySyncPostgresAcceptance|DailySyncImmediateHandoff|Sidebar)' ./app/market/infrastructure/postgres
COVERAGE_SCAN_TEST_DSN="$dsn/scale?sslmode=disable" COVERAGE_SCAN_SCALE=2 go test -count=1 -v -run '^TestCoverageScanScale$' ./app/market/infrastructure/postgres
