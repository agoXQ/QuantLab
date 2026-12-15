#!/bin/sh
# Fresh database for this invocation. No application data or volumes are mounted.
set -eu
password=$(openssl rand -hex 24)
container=$(docker run --rm -d -e POSTGRES_PASSWORD="$password" -p 127.0.0.1::5432 postgres:16-alpine)
trap 'docker stop "$container" >/dev/null' EXIT
port=$(docker port "$container" 5432/tcp | cut -d: -f2)
for i in $(seq 1 30); do
 if docker exec "$container" pg_isready -h 127.0.0.1 -U postgres >/dev/null; then break; fi
 sleep 1
done
export MCP_TEST_DSN="postgres://postgres:$password@127.0.0.1:$port/postgres?sslmode=disable"
if [ "${MCP_PLAN_PROBE:-0}" = 1 ]; then
 go test -timeout=180s -tags=integration -count=1 -v ./app/backtest/internal/server -run '^(TestEvidencePlans|TestEvidenceProbeWiring)$'
 exit 0
fi
export STRATEGY_TEST_DSN="$MCP_TEST_DSN"
go test -p 1 -tags=integration -count=1 ./app/user/internal/server ./app/mcp/... ./app/strategy/tests ./app/gateway/interfaces/handler
BACKTEST_TEST_DSN="$MCP_TEST_DSN" go test -count=1 ./app/backtest/tests -run '^TestPostgres'
go test -timeout=90s -tags=integration -count=1 -v ./app/backtest/tests -run "^TestResearch"
