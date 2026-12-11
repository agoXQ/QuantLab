#!/usr/bin/env bash
# Only import snapshot schema into empty databases, atomically. Later migrations
# are idempotently applied by each service at startup.
set -euo pipefail
APP_DIR=${APP_DIR:-/opt/quantlab}
compose=(docker compose --env-file "$APP_DIR/production.env" -f "$APP_DIR/deploy/production/compose.yml")
for db in quantlab_market_data quantlab_formula quantlab_strategy quantlab_backtest quantlab_training quantlab_user quantlab_community quantlab_notification; do
  sql="$APP_DIR/deploy/schema/$db.sql"
  test -s "$sql" || { echo "Missing schema: $db" >&2; exit 1; }
  exists=$("${compose[@]}" exec -T postgresql psql -U quantlab -d quantlab_platform -tAc "SELECT 1 FROM pg_database WHERE datname='$db'")
  if [[ "$exists" != 1 ]]; then
    "${compose[@]}" exec -T postgresql createdb -U quantlab "$db"
  fi
  count=$("${compose[@]}" exec -T postgresql psql -U quantlab -d "$db" -tAc "SELECT count(*) FROM pg_tables WHERE schemaname='public'")
  if [[ "$count" == 0 ]]; then
    echo "==> Initialize schema: $db"
    "${compose[@]}" exec -T postgresql psql -U quantlab -d "$db" --single-transaction -v ON_ERROR_STOP=1 < "$sql"
  else
    echo "==> Preserve existing schema/data: $db"
  fi
done

# Portfolio owns its schema migration and has no historical snapshot to import.
if [[ $("${compose[@]}" exec -T postgresql psql -U quantlab -d quantlab_platform -tAc "SELECT 1 FROM pg_database WHERE datname='quantlab_portfolio'") != 1 ]]; then
  "${compose[@]}" exec -T postgresql createdb -U quantlab quantlab_portfolio
fi
