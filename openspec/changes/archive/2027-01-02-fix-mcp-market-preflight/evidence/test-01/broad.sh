set -eo pipefail
cd "$x/test"
shasum -a256 -c "$e/test.lock"
go test -count=1 -p 3 ./app/backtest/... ./app/mcp/... ./app/market/... ./app/gateway/... ./pkg/replaydata/... ./app/formula/... >"$x/broad.raw" 2>&1 || { grep -E '^(--- FAIL|FAIL|panic|fatal|# )' "$x/broad.raw" |head -20; exit 1; }
grep -E '^(ok[[:space:]]|\?)' "$x/broad.raw" > "$e/broad.log"
grep -c '^ok' "$e/broad.log"
go vet -p 3 ./app/backtest/... ./app/mcp/... ./app/market/infrastructure/postgres/... ./pkg/replaydata/...
echo vet_pass
shasum -a256 -c "$e/test.lock"
