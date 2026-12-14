#!/usr/bin/env bash
# Apply the market release to an existing production installation.
set -Eeuo pipefail
umask 077
stage=${1:?release directory required}
seed_day=${2:?latest published trading day required}
[[ $EUID == 0 && "$seed_day" =~ ^[0-9]{4}-[0-9]{2}-[0-9]{2}$ ]]
app=/opt/quantlab
web=/var/www/quantlab
db=quantlab-production-postgresql-1
gateway=http://127.0.0.1:8000
services=(market community gateway)
binaries=(market community gateway market-backfill market-sync)
units=(quantlab-market-sync.service quantlab-market-backfill.service quantlab-market-backfill.timer quantlab-market-history.service quantlab-market-history.timer
       quantlab-chart-history.service quantlab-chart-history.timer quantlab-chart-repair.service quantlab-chart-repair.timer quantlab-chart-daily.service quantlab-chart-daily.timer)
dropin=/etc/systemd/system/quantlab@market.service.d/chart.conf
exec 8>/run/quantlab-release.lock
flock -n 8
test -L "$web/current"
test -s "$stage/web/index.html"
test -s "$app/market-backfill.env"
test -s "$app/market-sync.env"
for binary in "${binaries[@]}"; do test -s "$stage/bin/$binary"; done
for job in market-sync market-backfill market-history chart-history chart-repair chart-daily; do
  case "$(systemctl show -p ActiveState --value "quantlab-$job.service")" in
    active|activating|deactivating)
    echo "Wait for active market job: $job" >&2
    exit 1 ;;
  esac
done
nginx -t
old_web=$(readlink -f "$web/current")
release=$(date -u +%Y%m%dT%H%M%SZ)-$$
backup="$app/backups/market-$release"
new_web="$web/releases/market-$release"
install -d -m 700 "$backup" "$backup/bin" "$backup/units"
printf '%s\n' "$old_web" > "$backup/previous-web"
for binary in "${binaries[@]}"; do
  if [[ -f "$app/bin/$binary" ]]; then cp -p "$app/bin/$binary" "$backup/bin/"; fi
done
for unit in "${units[@]}"; do
  if [[ -f "/etc/systemd/system/$unit" ]]; then cp -p "/etc/systemd/system/$unit" "$backup/units/"; fi
done
if [[ -f "$dropin" ]]; then cp -p "$dropin" "$backup/units/chart.conf"; fi
for job in market-sync market-backfill market-history chart-history chart-repair chart-daily; do
  if systemctl is-enabled --quiet "quantlab-$job.timer"; then
    touch "$backup/units/$job.enabled"
  fi
done
docker exec "$db" pg_dump -U quantlab -d quantlab_market_data -Fc -Z 1 > "$backup/market.dump"
docker exec "$db" pg_dump -U quantlab -d quantlab_community -Fc > "$backup/community.dump"
test -s "$backup/market.dump"
test -s "$backup/community.dump"
printf 'Rollback files: %s\n' "$backup"
restore() {
  local code=$?
  if [[ "$code" == 0 ]]; then return; fi
  trap - EXIT
  set +e
  echo "Market release failed; restoring previous binaries, timers and web release" >&2
  for job in market-backfill market-history chart-history chart-repair chart-daily; do
    if [[ ! -e "$backup/units/$job.enabled" ]]; then
      systemctl disable --now "quantlab-$job.timer" >/dev/null 2>&1
    fi
  done
  for binary in "${binaries[@]}"; do
    if [[ -f "$backup/bin/$binary" ]]; then
      cp -p "$backup/bin/$binary" "$app/bin/.$binary.rollback"
      mv -f "$app/bin/.$binary.rollback" "$app/bin/$binary"
    else
      rm -f "$app/bin/$binary"
    fi
  done
  for unit in "${units[@]}"; do
    if [[ -f "$backup/units/$unit" ]]; then
      cp -p "$backup/units/$unit" "/etc/systemd/system/$unit"
    else
      rm -f "/etc/systemd/system/$unit"
    fi
  done
  if [[ -f "$backup/units/chart.conf" ]]; then cp -p "$backup/units/chart.conf" "$dropin"; else rm -f "$dropin"; fi
  systemctl daemon-reload
  for service in "${services[@]}"; do systemctl restart "quantlab@$service"; done
  ln -s "$old_web" "$web/.restore-$release"
  mv -Tf "$web/.restore-$release" "$web/current"
  exit "$code"
}

apply_schema() {
  local database=$1 file=$2
  { printf '%s\n' "SET LOCAL lock_timeout = '10s';"; cat "$file"; } |
    docker exec -i "$db" psql -X -U quantlab -d "$database" --single-transaction -q -v ON_ERROR_STOP=1 -f -
}
apply_schema quantlab_market_data "$stage/deploy/market-ingest.sql"
apply_schema quantlab_community "$stage/deploy/community.sql"

trap restore EXIT
for binary in "${binaries[@]}"; do
  install -m 755 "$stage/bin/$binary" "$app/bin/.$binary.$release"
  mv -f "$app/bin/.$binary.$release" "$app/bin/$binary"
done
install -d -m 755 "$(dirname "$dropin")"
printf '[Service]\nEnvironmentFile=/opt/quantlab/market-backfill.env\n' | install -m 644 /dev/stdin "$dropin"
systemctl daemon-reload
for service in "${services[@]}"; do systemctl restart "quantlab@$service"; done

# Test both writers on one known published session before switching schedules.
set -a
source "$app/market-sync.env"
source "$app/market-backfill.env"
set +a
runuser -u quantlab -- "$app/bin/market-sync" --provider daoshare --request-interval 350ms --start "$seed_day" --end "$seed_day" --refresh-days 1 --timeout 10m
runuser -u quantlab -- "$app/bin/market-backfill" --mode incremental --start "$seed_day" --end "$seed_day" --timeout 10m
runuser -u quantlab -- "$app/bin/market-backfill" --mode backfill --start 2020-01-01 --end "$seed_day" --datasets moneyflow_mkt_dc --timeout 10m
unset DAOSHARE_API_KEY MARKET_SYNC_DSN

python3 - "$gateway" "$seed_day" <<'PY'
import json
import sys
from urllib.error import HTTPError
from urllib.request import urlopen
base, day = sys.argv[1:]
market = base + "/api/v1/markets/"
def get(url):
    with urlopen(url, timeout=15) as response:
        body = json.load(response)
        assert body["code"] == 0, url
        return body["data"]
r = get(market + "overview")
assert r["date"] == day and r["breadth"]["stock_count"] > 1000
r = get(market + "funds")
assert r["date"] == day and r["market"] and len(r["trend"]) == 20 and all(g["status"] == "complete" for g in r["groups"])
r = get(market + "sectors")
assert r["date"] == day and len(r["items"]) > 100
matched = next(x for x in r["items"] if x["name"] == "银行")
members = get(market + "sectors/" + matched["code"])["members"]
assert any(x["code"] == "000001.SZ" and x["amount"] and x["net_amount"] is not None for x in members)
r = get(market + "etfs")
assert r["date"] == day and len(r["items"]) > 100
r = get(market + "quotes/000001/history?chart=true&to=" + day)
assert r["chart_ready"] and len(r["items"]) >= 60 and r["items"][-1]["trade_date"] == day
get(base + "/api/v1/community/feed")
get(base + "/api/v1/dashboard/metrics")
for url in (base + "/api/v1/watchlist", market + "quotes/000001/prediction/poll"):
    try:
        urlopen(url, timeout=10)
        raise AssertionError("anonymous request succeeded: " + url)
    except HTTPError as error:
        assert error.code == 401, url
print("Dashboard, chart, community, legacy gateway and authentication acceptance passed")
PY

docker exec -i "$db" psql -X -U quantlab -d quantlab_market_data -v ON_ERROR_STOP=1 -v seed="$seed_day" <<'SQL'
SELECT dataset, status, row_count FROM market_ingest.batch WHERE trade_date=:'seed'::date ORDER BY dataset;
SELECT dataset, trade_date, bar_count FROM market_sync_day WHERE trade_date=:'seed'::date;
SELECT 1/count(*)::int AS canonical_checkpoint_present FROM market_sync_day
 WHERE dataset='tushare-daily-raw-v1' AND trade_date=:'seed'::date AND bar_count>1000;
SELECT 1/count(*)::int AS research_schema_present FROM pg_tables
 WHERE schemaname='market_research' AND tablename='stock_prediction_vote';
SQL

for unit in "${units[@]}"; do install -m 644 "$stage/deploy/$unit" "/etc/systemd/system/$unit"; done
install -m 644 "$stage/deploy/MARKET_BACKFILL.md" "$app/deploy/MARKET_BACKFILL.md"
install -m 755 "$stage/deploy/update-market.sh" "$app/deploy/production/update-market.sh"
for unit in "${units[@]}"; do install -m 644 "$stage/deploy/$unit" "$app/deploy/$unit"; done
systemctl daemon-reload
systemctl enable --now quantlab-market-sync.timer quantlab-market-backfill.timer quantlab-market-history.timer quantlab-chart-{history,repair,daily}.timer

install -d -m 755 "$new_web"
cp -R "$stage/web/." "$new_web/"
if [[ -d "$old_web/assets" ]]; then cp -an "$old_web/assets/." "$new_web/assets/"; fi
chmod -R a+rX "$new_web"
ln -s "$new_web" "$web/.market-$release"
mv -Tf "$web/.market-$release" "$web/current"
for path in / /markets/funds /markets/sectors /markets/000001 /healthz; do
  curl -fsS --max-time 10 "http://127.0.0.1$path" -o /dev/null
done
printf 'Published web: %s\n' "$new_web"
systemctl list-timers --all 'quantlab-market*'
