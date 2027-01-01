set -eo pipefail
cd "$x/test"
export PYTHONDONTWRITEBYTECODE=1
dsn='postgres://postgres@127.0.0.1:57284'
cid=c46bc8cb74565e2ace0bd57eb0aa8414ba74b9fb82656e225961ea2c53dbe85f
test "$(docker port "$cid" 5432)" = 127.0.0.1:57284

docker exec "$cid" createdb -U postgres wide
QL_SYNTHETIC_WIDE=1 MCP_TEST_DSN="$dsn/wide?sslmode=disable" go test -tags='integration replaybench' -timeout 30m -count=1 -run '^TestMarketPreflightReplica$' -v ./app/backtest/tests
