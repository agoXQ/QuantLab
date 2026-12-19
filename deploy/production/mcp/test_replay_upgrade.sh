#!/usr/bin/env bash
# Isolated PostgreSQL only. Creates fresh test databases, never accepts a target DSN.
set -euo pipefail
container=${1:?supply an isolated PostgreSQL test container}
base=52d60df8a08713ddb42c09ce6f31dc7477c77438
case "$container" in ql-rcpg-*) ;; *) exit 2 ;; esac
prefix="rc_${RANDOM}_$$"
sql() { docker exec -i "$container" psql -XqAt -v ON_ERROR_STOP=1 -U postgres -1 -f - -d "$db"; }
for kind in market backtest mcp; do
  case $kind in
    market) files=(app/market/infrastructure/postgres/market_ingest/schema.sql);;
    backtest) files=(app/backtest/migrations/000{1_init,2_daily_replay,3_mcp}.sql);;
    mcp) files=(app/mcp/infrastructure/oauth/schema.sql);;
  esac
  db="${prefix}_$kind"
  docker exec "$container" createdb -U postgres "$db"
  for f in "${files[@]}"; do git show "$base:$f" | sql; done
  case $kind in
  market) sql <<'SQL'
INSERT INTO market_ingest.daily_revision(source,dataset,trade_date,field_version,visible_at,row_count,fingerprint)
VALUES ('test','test',current_date,1,now(),0,'test');
SQL
  ;;
  backtest) sql <<'SQL'
INSERT INTO backtest_job(user_id,formula,universe,initial_capital,start_date,end_date,status)
 SELECT 7,'x','{}',100,current_date,current_date,s FROM unnest(ARRAY['COMPLETED','RUNNING']) s;
INSERT INTO backtest_dispatch(job_id,input_digest,coverage,generation) VALUES(2,'a','b',3);
INSERT INTO backtest_command_receipt VALUES(gen_random_uuid(),7,'x',2,'QUEUED','','backtest_run',now());
SQL
  ;;
  mcp) sql <<'SQL'
INSERT INTO mcp.clients VALUES ('test','test');
INSERT INTO mcp.grants(id,owner_id,client_id,resource,scopes,expires_at)
 VALUES(gen_random_uuid(),7,'test','test','{}',now()+interval '1 hour');
INSERT INTO mcp.operations(command_id,operation_id,owner_id,client_id,grant_id,action,fingerprint,digest,needs_read,expires_at,state)
 SELECT gen_random_uuid(),gen_random_uuid(),7,'test',id,'backtest_run','x','test',false,expires_at,'accepted' FROM mcp.grants;
INSERT INTO mcp.usage_ledger(command_id,owner_id,grant_id,period,state)
 SELECT command_id,7,grant_id,current_date,'held' FROM mcp.operations;
SQL
  ;;
  esac
  last="${files[${#files[@]}-1]}"
  sql < "$last"
  sql < "$last"
  case $kind in
  market) test "$(echo "select revision_scope from market_ingest.daily_revision" | sql)" = full ;;
  backtest)
  test "$(sql <<'SQL'
UPDATE backtest_job SET status='FAILED',error_message='INPUT_SNAPSHOT_CHANGED' WHERE id=2;
UPDATE backtest_job SET status=status;
SELECT (SELECT count(*) FROM backtest_terminal WHERE generation=3 AND cause='INPUT_SNAPSHOT_CHANGED'),
 (SELECT count(*) FROM backtest_outcome),(SELECT count(*) FROM backtest_job WHERE status='COMPLETED'),
 (SELECT count(*) FROM pg_trigger WHERE tgrelid='backtest_job'::regclass AND tgname IN ('journal_execution','emit_research_terminal','backtest_completed_sample'));
SQL
)" = '1|1|1|3' ;;
  mcp)
  test "$(sql <<'SQL'
SELECT state,settlement_version,decision IS NULL FROM mcp.usage_ledger;
UPDATE mcp.operations SET state='dispatching';
UPDATE mcp.operations SET state='succeeded',job_id=2;
SELECT state,settlement_version FROM mcp.usage_ledger;
SQL
)" = $'held|1|t\nconsumed|1' ;;
  esac
  echo "$kind upgrade and reentry PASS"
done