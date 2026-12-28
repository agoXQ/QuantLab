#!/bin/bash
# Post-run catalog metadata only. pg_stat_all_tables records the most recent event per table.
set -eu
test "$PG4" = ql-bt-approval-v4-20261228
test "$(docker inspect --format '{{.Id}}' "$PG4")" = "$(cat "$E/container.id")"
date -u '+%Y-%m-%d %H:%M:%S %Z'
docker exec -i "$PG4" bash -se <<'SH'
set -eu
export PGUSER=press PGDATABASE=postgres
psql -XAt -v ON_ERROR_STOP=1 -c "SELECT clock_timestamp(), pg_postmaster_start_time(); SHOW log_autovacuum_min_duration;SHOW autovacuum;SHOW autovacuum_work_mem;SHOW maintenance_work_mem;SHOW work_mem;"
psql -XAt -v ON_ERROR_STOP=1 -c "SELECT datname FROM pg_database WHERE datallowconn AND NOT datistemplate ORDER BY datname" |
while read -r db;do
  [[ "$db" =~ ^[a-z0-9_]+$ ]]
  psql -XAt -v ON_ERROR_STOP=1 -d "$db" -c "
    WITH events AS (SELECT relid,schemaname,relname,kind,finished FROM pg_stat_all_tables,
    LATERAL (VALUES ('analyze',last_autoanalyze),('vacuum',last_autovacuum)) AS e(kind,finished))
    SELECT current_database(),schemaname,relname,kind,finished AT TIME ZONE 'UTC'
    FROM events WHERE finished BETWEEN TIMESTAMPTZ '2026-12-27 19:44:30+00' AND TIMESTAMPTZ '2026-12-27 19:45:15+00'
    OR finished BETWEEN TIMESTAMPTZ '2026-12-27 20:28:15+00' AND TIMESTAMPTZ '2026-12-27 20:29:05+00'
    ORDER BY finished;"
done
SH
