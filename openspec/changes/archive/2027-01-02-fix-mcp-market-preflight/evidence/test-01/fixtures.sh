set -eo pipefail
cd "$x/test"
export PYTHONDONTWRITEBYTECODE=1
dsn='postgres://postgres@127.0.0.1:56299'
cid=48ad598e2f252b67d36da1cd565b60ed0dcfb30e1626488f2ee419a49876474f
test "$(docker port "$cid" 5432)" = 127.0.0.1:56299

sh deploy/production/market-space/lab.sh
QL_TEST_PG="$dsn/frozen?sslmode=disable" COVERAGE_SCAN_TEST_DSN="$dsn/coverage?sslmode=disable" go test -v -count=1 ./app/backtest/infrastructure/frozen
go test -v -count=1 -run '^Test(ClosingAfterDelisting|FrozenHalt|HistoryWindows)$' ./app/backtest/application/backtest
sh scripts/market-data/test_analysis_pg.sh
FORWARD_SCALE_DSN="$dsn/forward?sslmode=disable" go test -v -timeout 8m -count=1 -run '^TestForwardHistoryMarketScale$' ./app/backtest/internal/svc
echo supplementary_pass
