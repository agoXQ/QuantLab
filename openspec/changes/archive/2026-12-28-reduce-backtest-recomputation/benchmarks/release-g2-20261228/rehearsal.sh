#!/bin/bash
# Local, synthetic PG16 rehearsal. Capture stdout and stderr outside this script.
set -euo pipefail
test "$PG4" = ql-bt-prodcheck-g2-20261228
test -d "$T" && test -d "$E" || exit 1
expected=$(cat "$E/container.id")
[[ "$expected" =~ ^[0-9a-f]{64}$ ]] || exit 1
db_exec() {
    test "$(docker inspect --format '{{.Id}}' "$PG4")" = "$expected" || exit 1
    docker exec -i "$PG4" "$@"
}
sql() {
    db_exec psql -X -U press -h /var/run/postgresql -d "$1" -v ON_ERROR_STOP=1 -qAt -1 -f -
}
# No persistent file on the host. Each invocation creates two new isolated databases.
tmp=$(db_exec mktemp -d /tmp/ql_bt_rehearsal_XXXXXXXX </dev/null)
[[ "$tmp" =~ ^/tmp/ql_bt_rehearsal_[a-zA-Z0-9]{8}$ ]] || exit 1
live=$(basename "$tmp")
restore="$live"_restore
archive="$tmp/before_0006.dump"
printf 'rehearsal=%s restore=%s\n' "$live" "$restore"
for db in "$live" "$restore"; do
    db_exec createdb -U press -h /var/run/postgresql -T template0 "$db" </dev/null
done
cd "$T/app/backtest/migrations"
for ddl in 0001_init.sql 0002_daily_replay.sql 0003_mcp.sql 0004_forward.sql 0005_list_visibility.sql; do
    sql "$live" < "$ddl"
done
sql "$live" <<'SQL'
INSERT INTO backtest_job(user_id,formula,universe,initial_capital,start_date,end_date,status,config)
VALUES (77,'CLOSE>0',ARRAY['000001'],1000,'2025-01-02','2025-01-03','COMPLETED',
        '{"verified_sessions":{},"replay_data":{}}');
INSERT INTO backtest_report(job_id,start_date,end_date,initial_capital,final_asset,
                            total_return,annual_return,volatility,sharpe_ratio,max_drawdown,win_rate)
SELECT id,start_date,end_date,initial_capital,1010,0.01,1.26,0,0,0,0 FROM backtest_job;
INSERT INTO backtest_preflight(id,owner_id,client_id,grant_id,digest,body,expires_at)
VALUES ('00000000-0000-4000-8000-000000000001',77,'legacy','00000000-0000-4000-8000-000000000077',
        'synthetic','legacy-input',now()+interval '10 minutes');
INSERT INTO replay_manifest(snapshot_id,owner_id,manifest) VALUES ('legacy-1',77,'fixture');
INSERT INTO replay_ref(kind,subject_id,snapshot_id) SELECT 'preview',id::text,'legacy-1' FROM backtest_preflight;
SQL

# Compare the full pre-existing rows, including timestamps and opaque bytes.
legacy_rows() {
    sql "$1" <<'SQL'
SET LOCAL TIME ZONE 'UTC';
SELECT jsonb_build_array(to_jsonb(j),to_jsonb(r),to_jsonb(p)-'delivery',to_jsonb(x),to_jsonb(m))
FROM backtest_job j JOIN backtest_report r ON j.id=r.job_id
CROSS JOIN backtest_preflight p JOIN replay_ref x ON x.subject_id=p.id::text
JOIN replay_manifest m ON m.snapshot_id=x.snapshot_id
WHERE j.status='COMPLETED' AND r.final_asset=1010 AND p.body='legacy-input'::bytea;
SQL
}
check_before() {
    test "$(sql "$1" <<'SQL'
SELECT count(*) FROM pg_attribute WHERE attrelid='backtest_preflight'::regclass
 AND attname='delivery' AND NOT attisdropped;
SQL
)" = 0
}
check_before "$live"
before=$(legacy_rows "$live")
test -n "$before"
db_exec pg_dump -U press -h /var/run/postgresql -Fc -d "$live" -f "$archive" </dev/null
db_exec pg_restore -U press -h /var/run/postgresql --single-transaction --exit-on-error \
    -d "$restore" "$archive" </dev/null
check_before "$restore"
test "$before" = "$(legacy_rows "$restore")"
echo "Pre-upgrade backup restored into an empty database. Legacy job, report, preview and reference match."

for pass in 1 2; do
    sql "$live" < 0006_preflight_delivery.sql
    test "$before" = "$(legacy_rows "$live")"
    sql "$live" <<'SQL'
DO $test$
BEGIN
 IF NOT EXISTS (SELECT FROM pg_attribute WHERE attrelid='backtest_preflight'::regclass
   AND attname='delivery' AND atttypid='smallint'::regtype AND attnotnull AND atthasdef AND NOT attisdropped)
   OR (SELECT count(*) FROM backtest_preflight WHERE delivery=0) <> 1 THEN
   RAISE EXCEPTION 'invalid delivery column or legacy default';
 END IF;
 IF NOT EXISTS (SELECT FROM pg_index WHERE indexrelid='backtest_preflight_unclaimed'::regclass
   AND indrelid='backtest_preflight'::regclass AND indisvalid AND indisready AND indpred IS NOT NULL
   AND indnkeyatts=1 AND pg_get_indexdef(indexrelid,1,true)='expires_at')
   OR NOT EXISTS (SELECT FROM pg_index WHERE indexrelid='backtest_receipt_created_job'::regclass
   AND indrelid='backtest_command_receipt'::regclass AND indisvalid AND indisready AND indpred IS NOT NULL
   AND indnkeyatts=2 AND pg_get_indexdef(indexrelid,1,true)='job_id'
   AND pg_get_indexdef(indexrelid,2,true)='owner_id') THEN
   RAISE EXCEPTION 'missing or invalid partial indexes';
 END IF;
 BEGIN
   UPDATE backtest_preflight SET delivery=3;
   RAISE EXCEPTION 'invalid delivery accepted';
 EXCEPTION WHEN check_violation THEN NULL;
 END;
END
$test$;
SELECT indexdef FROM pg_indexes WHERE schemaname='public'
 AND indexname IN ('backtest_preflight_unclaimed','backtest_receipt_created_job') ORDER BY indexname;
SQL
    echo "0006 pass $pass verified"
done

# Exercise SQL eligibility only. Signed RPCs, retry and collection need the Go tests.
sql "$live" <<'SQL'
DO $test$
DECLARE
  legacy_id uuid := '00000000-0000-4000-8000-000000000001';
  fresh_id uuid := '00000000-0000-4000-8000-000000000002';
  grant_key uuid := '00000000-0000-4000-8000-000000000077';
  n integer;
BEGIN
 INSERT INTO backtest_preflight(id,owner_id,client_id,grant_id,digest,body,expires_at)
 VALUES ('00000000-0000-4000-8000-000000000003',77,'old-writer',grant_key,
         'old-shape','payload',now()+interval '10 minutes') RETURNING delivery INTO n;
 IF n IS DISTINCT FROM 0 THEN RAISE EXCEPTION 'old insert no longer defaults to 0'; END IF;
 INSERT INTO backtest_preflight(id,owner_id,client_id,grant_id,digest,body,expires_at,delivery)
 VALUES (fresh_id,77,'v4',grant_key,'new','payload',now()+interval '10 minutes',1);
 UPDATE backtest_preflight SET command_id='00000000-0000-4000-8000-000000000007'
 WHERE id=fresh_id AND delivery IN (0,2) AND command_id IS NULL;
 IF FOUND THEN RAISE EXCEPTION 'unacknowledged preview claimed'; END IF;
 FOR i IN 1..2 LOOP
   UPDATE backtest_preflight SET delivery=2
   WHERE id=fresh_id AND owner_id=77 AND client_id='v4' AND grant_id=grant_key AND digest='new'
   AND delivery IN (1,2) AND command_id IS NULL AND body IS NOT NULL AND expires_at>clock_timestamp();
   IF NOT FOUND THEN RAISE EXCEPTION 'ack or duplicate ack failed'; END IF;
 END LOOP;
 UPDATE backtest_preflight SET command_id=CASE WHEN id=legacy_id THEN
   '00000000-0000-4000-8000-000000000008'::uuid ELSE '00000000-0000-4000-8000-000000000009'::uuid END
 WHERE id IN (legacy_id,fresh_id) AND delivery IN (0,2) AND command_id IS NULL;
 GET DIAGNOSTICS n = ROW_COUNT;
 IF n <> 2 THEN RAISE EXCEPTION 'legacy or acknowledged preview ineligible'; END IF;
 UPDATE backtest_preflight SET command_id='00000000-0000-4000-8000-000000000010'
 WHERE id=fresh_id AND delivery IN (0,2) AND command_id IS NULL;
 IF FOUND THEN RAISE EXCEPTION 'duplicate claim allowed'; END IF;
END
$test$;
SQL
check_before "$restore"
test "$before" = "$(legacy_rows "$restore")"
echo "REHEARSAL OK. Restored baseline remains unmodified. No post-cutover data recovery tested."
