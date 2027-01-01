set -eo pipefail
cd "$x/test"
export PYTHONDONTWRITEBYTECODE=1
dsn='postgres://postgres@127.0.0.1:56299'
cid=48ad598e2f252b67d36da1cd565b60ed0dcfb30e1626488f2ee419a49876474f
test "$(docker port "$cid" 5432)" = 127.0.0.1:56299

for db in ql_trend_test frozen pieces durable coverage reconcile_test; do docker exec "$cid" createdb -U postgres "$db"; done
export PATH="/private/tmp/ql-preflight-981c-py/bin:$PATH"
python -c "import psycopg;print(psycopg.__version__)"
(cd scripts/market-data; python -B -m unittest test_reconcile test_incremental test_history_audit; DSN="$dsn/reconcile_test?sslmode=disable" python -B reconcile_pg.py)
echo reconcile_pass
TREND_TEST_DSN="$dsn/ql_trend_test?sslmode=disable" go test -v -count=1 -run 'Test(IndexCoverageBySymbol|Benchmark)' ./app/backtest/infrastructure/marketdata
(cd scripts/market-data; sed '/^\\i years.sql/r years.sql
/^\\i years.sql/d' test_years.sql |docker exec -i "$cid" psql -XqAt -v ON_ERROR_STOP=1 -U postgres -d durable)
REPLAY_TEST_DSN="$dsn/durable?sslmode=disable" PACK_TEST_DSN="$dsn/pieces?sslmode=disable" go test -count=1 -v -run '^Test(DurablePreview|PackProof)$' ./app/market/infrastructure/postgres
QL_TEST_PG="$dsn/frozen?sslmode=disable" COVERAGE_SCAN_TEST_DSN="$dsn/coverage?sslmode=disable" go test -v -count=1 ./app/backtest/infrastructure/frozen
go test -v -count=1 -run '^Test(ClosingAfterDelisting|FrozenHalt|HistoryWindows)$' ./app/backtest/application/backtest
sh scripts/market-data/test_analysis_pg.sh
FORWARD_SCALE_DSN="$dsn/forward?sslmode=disable" go test -v -timeout 8m -count=1 -run '^TestForwardHistoryMarketScale$' ./app/backtest/internal/svc
echo supplementary_pass
