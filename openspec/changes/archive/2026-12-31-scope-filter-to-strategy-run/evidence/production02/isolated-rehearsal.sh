set -euo pipefail
test "$(hostname)" = VM-0-11-ubuntu
cd /opt/quantlab/backups/filter-6a7984ba-9109c653-02
test ! -e deployed.json
grep -q '"event": "recovered"' events.log
sha256sum *.dump *.bin events.log
sha256sum /opt/quantlab/backups/core-web-d6fe46c-926455a-02/deployed.json
stat -c '%n %d/%i' . /opt/quantlab/.stage-filter-6a7984ba-9109c653-02 /var/www/quantlab/releases/filter-6a7984ba-9109c653-02
image=sha256:f51ef2d1f65ca79c1226b226a86cc91768d1782dafbd825cb9478bd173f2f8b5
test "$(docker inspect quantlab-production-postgresql-1 --format '{{.Image}}')" = "$image"
uid=$(docker run --pull=never --rm -d --name ql-filter-02-restore-diagnosis --network none --memory=512m --cpus=1 --tmpfs /var/lib/postgresql/data:rw,nosuid,nodev,size=310m -e POSTGRES_USER=quantlab -e POSTGRES_HOST_AUTH_METHOD=trust "$image" postgres -c listen_addresses=127.0.0.1 -c shared_buffers=24MB -c compute_query_id=on -c shared_preload_libraries=monitor)
test "${#uid}" = 64
trap 'docker stop "$uid" >/dev/null' EXIT
test "$(docker inspect "$uid" --format '{{.HostConfig.NetworkMode}} {{.Image}} {{.Name}}')" = "none $image /ql-filter-02-restore-diagnosis"
echo "$uid isolated"
for k in {1..75}; do
 if docker exec "$uid" pg_isready -q -h 127.0.0.1 -U quantlab; then break; fi
 sleep .5
done
db=quantlab_market_data
docker exec "$uid" createdb -U quantlab "$db"
docker exec -i "$uid" pg_restore --exit-on-error --no-owner --no-privileges --no-tablespaces -U quantlab -d "$db" < "$db.dump"
for table in market_ingest.daily_revision_row bao_history_v1.observation; do
 docker exec -i "$uid" psql -Xq -U quantlab -v ON_ERROR_STOP=1 -d "$db" -c "copy $table from stdin (format binary)" < "$table.bin"
done
docker exec -i "$uid" psql -XAt -U quantlab -v ON_ERROR_STOP=1 -d "$db" <<'SQL'
show shared_preload_libraries;
select (select count(*) from market_ingest.daily_revision),(select count(*) from market_ingest.stock_suspension),(select count(*) from market_ingest.daily_revision_row where revision_id=5515),(select fingerprint from market_ingest.daily_revision where id=5515);
select symbol,count(distinct trade_date) from bao_history_v1.latest where symbol in ('sh.000300','sh.000001') and trade_date between '2025-09-25' and '2026-12-11' group by 1;
SQL
stage=/opt/quantlab/.stage-filter-6a7984ba-9109c653-02
test "$(stat -c '%d/%i' "$stage")" = "64514/146170"
test "$(sha256sum "$stage/be/bin/market-backfill" | cut -d ' ' -f1)" = e640c599e8a3e3ea283a33ed3fd1dc462f5f42b41c63bb1bb4d3baa8e9dace8c
test "$(sha256sum "$stage/be/bin/correct-suspension" | cut -d ' ' -f1)" = a72fe3ed8eb8cd22d1b171cab4d55efef90855d6d054718d2bc35a6e382a0dba
for x in market-backfill correct-suspension;do docker cp "$stage/be/bin/$x" "$uid:/tmp/$x";done
function copy_public_market_sample(){
 local tbl="$1" pred="$2"
 docker exec -e PGOPTIONS='-c default_transaction_read_only=on -c statement_timeout=8000' quantlab-production-postgresql-1 psql -Xq -U quantlab -d "$db" -v ON_ERROR_STOP=1 -c "copy (select * from $tbl where $pred) to stdout (format binary)" |docker exec -i "$uid" psql -Xq -U quantlab -d "$db" -v ON_ERROR_STOP=1 -c "copy $tbl from stdin (format binary)"
}
copy_public_market_sample public.trading_calendar "trade_date between '2025-09-25' and '2026-12-30'"
copy_public_market_sample market_ingest.daily_price "source='daoshare' and dataset='daily' and ts_code='688005.SH' and trade_date between '2026-01-13' and '2026-01-19'"
dsn=postgres://quantlab@127.0.0.1:5432/quantlab_market_data?sslmode=disable
function rehearse_isolated(){
 test "$(docker inspect "$uid" --format '{{.HostConfig.NetworkMode}} {{.Name}}')" = "none /ql-filter-02-restore-diagnosis"
 docker exec -u postgres -e TZ=Asia/Shanghai -e MARKET_SYNC_DSN="$dsn" "$uid" "$@"
}
echo 'isolated precheck'
rehearse_isolated /tmp/correct-suspension
rehearse_isolated /tmp/market-backfill --mode backfill --start 2025-09-25 --end 2026-12-11 --datasets bao_index_close --timeout 3m
rehearse_isolated /tmp/correct-suspension --apply-revision 5515
rehearse_isolated /tmp/correct-suspension
docker exec -i "$uid" psql -XAt -U quantlab -v ON_ERROR_STOP=1 -d "$db" <<'SQL'
select dataset,count(*),count(distinct r.trade_date),count(*)filter(where not r.withdrawn and r.revision_scope='full' and o.object_code=split_part(r.dataset,'/',2) and (o.payload->>'close')::float8=(a.bar->>3)::float8 and o.payload->>'digest'=a.digest and r.visible_at=((r.trade_date+time '23:59:59.999999') at time zone 'Asia/Shanghai')) from market_ingest.daily_revision r join market_ingest.daily_revision_row o on r.id=o.revision_id left join bao_history_v1.latest a on a.trade_date=r.trade_date and a.symbol='sh.'||left(o.object_code,6) where r.source='daoshare' and r.dataset in ('bao_index_close/000001.SH','bao_index_close/000300.SH') and r.trade_date between '2025-09-25' and '2026-12-11' group by 1 order by 1;
select count(*) from market_ingest.suspension_correction where old_id=5515;
SQL
docker stop "$uid"
trap - EXIT
for k in {1..25}; do
 if ! docker container inspect "$uid" >/dev/null 2>&1; then echo 'diagnostic container removed'; break; fi
 sleep .5
done
date -Is
