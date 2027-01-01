#!/usr/bin/env bash
# Read-only, production host. No service or data changes. Never run without authorized access.
set -euo pipefail
export LC_ALL=C
test "$(hostname -s)" = VM-0-11-ubuntu
pg=quantlab-production-postgresql-1
ro() { docker exec -i -e PGOPTIONS="-c default_transaction_read_only=on -c statement_timeout=3000 -c lock_timeout=300 -c idle_in_transaction_session_timeout=3000" "$pg" psql -qXAt -v ON_ERROR_STOP=1 -U quantlab -d "$1"; }
for sample in 1 2 3 4 5; do
date -Is
ro quantlab_backtest <<'PG'
BEGIN ISOLATION LEVEL REPEATABLE READ READ ONLY;
SELECT 'jobs/dispatch/previews',(SELECT count(*) FROM backtest_job WHERE status NOT IN ('COMPLETED','FAILED','CANCELLED')),(SELECT count(*) FROM backtest_dispatch WHERE due IS NOT NULL OR lease_until>now()),(SELECT count(*) FROM backtest_preflight WHERE expires_at>now() AND body IS NOT NULL AND command_id IS NULL);
SELECT 'state/dispatched/n/active-lease/oldest-min/progress-low/high',j.status,d.job_id IS NOT NULL,count(*),count(*) FILTER (WHERE d.lease_until>now()),floor(extract(epoch from now()-min(j.created_at))/60),round(min(j.progress)::numeric,4),round(max(j.progress)::numeric,4) FROM backtest_job j LEFT JOIN backtest_dispatch d ON d.job_id=j.id WHERE j.status NOT IN ('COMPLETED','FAILED','CANCELLED') GROUP BY 2,3;
SELECT 'worker/configured/active',count(*),sum(configured),sum(active) FROM backtest_worker_health WHERE seen>now()-interval '45s';
SELECT 'tx>60s',datname,state,coalesce(wait_event_type,'none'),count(*),floor(extract(epoch from now()-min(xact_start))) FROM pg_stat_activity WHERE backend_type='client backend' AND pid<>pg_backend_pid() AND xact_start<now()-interval '60 seconds' GROUP BY 2,3,4;
SELECT 'connections/waits/over60',count(*),count(*) filter (where wait_event_type='Lock'),count(*) filter(where xact_start<now()-interval '60 seconds') FROM pg_stat_activity WHERE backend_type='client backend';
ROLLBACK;
PG
ro quantlab_mcp <<'PG'
BEGIN READ ONLY;
SELECT 'mcp',(SELECT count(*) FROM mcp.operations WHERE due IS NOT NULL OR (state='awaiting_confirmation' AND expires_at>now())) + (SELECT count(*) FROM mcp.managed_inflight);
ROLLBACK;
PG
if [ "$sample" != 5 ];then sleep 18;fi
done
