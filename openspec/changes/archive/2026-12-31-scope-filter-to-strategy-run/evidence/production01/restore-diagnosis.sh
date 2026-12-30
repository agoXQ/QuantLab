set -euo pipefail
test "$(hostname)" = VM-0-11-ubuntu
cd /opt/quantlab/backups/filter-6a7984ba-9109c653-01
test ! -e deployed.json
grep -q '"event": "recovered"' events.log
sha256sum *.dump *.bin events.log
sha256sum /opt/quantlab/backups/core-web-d6fe46c-926455a-02/deployed.json
stat -c '%n %d/%i' . /opt/quantlab/.stage-filter-6a7984ba-9109c653-01 /var/www/quantlab/releases/filter-6a7984ba-9109c653-01
image=sha256:f51ef2d1f65ca79c1226b226a86cc91768d1782dafbd825cb9478bd173f2f8b5
test "$(docker inspect quantlab-production-postgresql-1 --format '{{.Image}}')" = "$image"
uid=$(docker run --pull=never --rm -d --name ql-filter-01-restore-diagnosis --network none --memory=512m --cpus=1 --tmpfs /var/lib/postgresql/data:rw,nosuid,nodev,size=310m -e POSTGRES_USER=quantlab -e POSTGRES_HOST_AUTH_METHOD=trust "$image" postgres -c listen_addresses=127.0.0.1 -c shared_buffers=24MB -c compute_query_id=on -c shared_preload_libraries=monitor)
test "${#uid}" = 64
trap 'docker stop "$uid" >/dev/null' EXIT
test "$(docker inspect "$uid" --format '{{.HostConfig.NetworkMode}} {{.Image}} {{.Name}}')" = "none $image /ql-filter-01-restore-diagnosis"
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
docker stop "$uid"
trap - EXIT
for k in {1..25}; do
 if ! docker container inspect "$uid" >/dev/null 2>&1; then echo 'diagnostic container removed'; break; fi
 sleep .5
done
date -Is
