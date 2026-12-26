#!/bin/bash
# Fresh install only, after backups. No modifications to existing service units.
set -euo pipefail
cd "$(dirname "$0")"
umask 077
dir=/etc/quantlab-mcp
test ! -e "$dir"
for file in schema.sql strategy.sql 0003_mcp.sql 0006_preflight_delivery.sql; do test -s "$file"; done
pg() {
    docker exec -i quantlab-production-postgresql-1 psql -Xq -v ON_ERROR_STOP=1 -U quantlab -d "$1" "${@:2}"
}
test "$(pg postgres -Atc "SELECT count(*) FROM pg_database WHERE datname='quantlab_mcp'")" = 0
test "$(pg postgres -Atc "SELECT count(*) FROM pg_roles WHERE rolname='ql_mcp'")" = 0
sh certs.sh "$dir"
chgrp quantlab "$dir" "$dir"/{mcp,gateway}.{key,crt} "$dir/control-ca.crt"
chmod 750 "$dir"
chmod 640 "$dir"/{mcp,gateway}.{key,crt} "$dir/control-ca.crt"
secret() { openssl rand -hex 32; }
pass=$(secret)
# Use psql password encryption rather than a plaintext ALTER ROLE.
pg postgres -c 'CREATE ROLE ql_mcp LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOINHERIT'
printf '\\password ql_mcp\n%s\n%s\n' "$pass" "$pass" | pg postgres
pg postgres -c 'CREATE DATABASE quantlab_mcp'
pg quantlab_mcp -1 -f - < schema.sql
pg quantlab_mcp <<'SQL'
REVOKE CREATE ON SCHEMA public FROM PUBLIC;
GRANT USAGE ON SCHEMA mcp TO ql_mcp;
GRANT SELECT, INSERT, UPDATE, DELETE ON ALL TABLES IN SCHEMA mcp TO ql_mcp;
GRANT USAGE, SELECT ON ALL SEQUENCES IN SCHEMA mcp TO ql_mcp;
SQL
pg quantlab_strategy -1 -f - < strategy.sql
pg quantlab_backtest -1 -f - < 0003_mcp.sql
pg quantlab_backtest -1 -f - < 0006_preflight_delivery.sql
echo MCP_SAVE_SECRET=$(secret) > "$dir/strategy.env"
echo MCP_BACKTEST_SECRET=$(secret) > "$dir/backtest.env"
for svc in gateway mcp; do
    cat > "$dir/$svc.env" <<ENV
MCP_PUBLIC_ORIGIN=https://quantlab.wang
MCP_CONTROL_ADDR=127.0.0.1:18100
MCP_CONTROL_CA=$dir/control-ca.crt
MCP_CONTROL_CERT=$dir/$svc.crt
MCP_CONTROL_KEY=$dir/$svc.key
ENV
done
cat "$dir/strategy.env" "$dir/backtest.env" >> "$dir/mcp.env"
cat >> "$dir/mcp.env" <<ENV
MCP_DB_DSN=postgres://ql_mcp:$pass@127.0.0.1:5432/quantlab_mcp?sslmode=disable
MCP_TOKEN_SECRET=$(secret)
MCP_LISTEN=127.0.0.1:8190
MCP_USER_ADDR=127.0.0.1:18101
MCP_FORMULA_ADDR=127.0.0.1:18102
MCP_STRATEGY_ADDR=127.0.0.1:18103
MCP_BACKTEST_ADDR=127.0.0.1:18104
MCP_ENABLED=false
MCP_SAVE_ENABLED=false
MCP_DIALOG_ENABLED=false
MCP_RUN_ENABLED=false
MCP_COMPARE_ENABLED=false
ENV
