#!/usr/bin/env bash
# Run as root after extracting the production release into /opt/quantlab.
set -euo pipefail
umask 077
APP_DIR=/opt/quantlab
[[ $EUID -eq 0 ]] || { echo 'Run as root' >&2; exit 1; }
source /etc/os-release
[[ "$ID" == ubuntu && "${VERSION_ID%%.*}" -ge 22 ]] || { echo 'Ubuntu 22.04+ required' >&2; exit 1; }
[[ $(uname -m) == x86_64 ]] || { echo 'x86_64 required' >&2; exit 1; }
# Prevent concurrent installation/sync configuration changes.
exec 9>/run/quantlab-install.lock
flock -n 9 || { echo 'Another installation is running' >&2; exit 1; }
apt-get update -qq
DEBIAN_FRONTEND=noninteractive apt-get install -y curl ca-certificates nginx python3-yaml
if ! command -v docker >/dev/null || ! docker compose version >/dev/null 2>&1; then
  curl --retry 3 --connect-timeout 15 -fsSL https://get.docker.com -o /tmp/quantlab-install-docker.sh
  DOWNLOAD_URL="${DOWNLOAD_URL:-https://mirrors.tuna.tsinghua.edu.cn/docker-ce}" sh /tmp/quantlab-install-docker.sh
  rm -f /tmp/quantlab-install-docker.sh
fi
systemctl enable --now docker
docker compose version >/dev/null
id -u quantlab &>/dev/null || useradd --system --no-create-home --shell /usr/sbin/nologin quantlab
market_timers=()
for job in market-sync market-backfill market-history chart-history chart-repair chart-daily; do
  timer="quantlab-$job.timer"
  if systemctl is-enabled --quiet "$timer" 2>/dev/null; then market_timers+=("$timer"); fi
  systemctl stop "$timer" "quantlab-$job.service" 2>/dev/null || true
done
restart_market_timers() {
  local code=$?
  trap - EXIT
  if (( ${#market_timers[@]} > 0 )); then
    systemctl start "${market_timers[@]}" || code=1
  fi
  exit "$code"
}
trap restart_market_timers EXIT
for job in securities-L securities-D securities-P calendar factors; do
  systemctl stop "quantlab-maintain-$job.timer" "quantlab-maintain@$job.service" 2>/dev/null || true
done
python3 "$APP_DIR/deploy/production/configure.py"
chown -R quantlab:quantlab "$APP_DIR/config"
chown quantlab:quantlab "$APP_DIR/.env" "$APP_DIR/market-sync.env"
chmod 600 "$APP_DIR/.env" "$APP_DIR/market-sync.env" "$APP_DIR/production.env" "$APP_DIR/production-secrets.json"
chmod 755 "$APP_DIR" "$APP_DIR/bin" "$APP_DIR/deploy" "$APP_DIR/deploy/production"
chmod 755 "$APP_DIR/bin/"*
# A host with an external tablespace must never lose its mandatory bind on redeploy.
if test -f /etc/quantlab/pg-market.enabled; then
  guarded="$APP_DIR/deploy/production/compose.yml"
  if ! grep -q '/ql-market/identity' "$guarded"; then
    python3 "$APP_DIR/deploy/production/market-space/guard.py" > "$guarded.new"
    mv "$guarded.new" "$guarded"
  fi
  test "$(findmnt -no UUID /srv/quantlab-data)" = f7733b5a-2374-44ec-acc0-22eb0181085f
fi
compose=(docker compose --env-file "$APP_DIR/production.env" -f "$APP_DIR/deploy/production/compose.yml")
"${compose[@]}" config --quiet
"${compose[@]}" up -d --wait --wait-timeout 180
bash "$APP_DIR/deploy/production/bootstrap-databases.sh"
install -m 644 "$APP_DIR/deploy/production/quantlab@.service" /etc/systemd/system/quantlab@.service
install -m 644 "$APP_DIR/deploy/quantlab-market-sync.service" "$APP_DIR/deploy/quantlab-market-sync.timer" /etc/systemd/system/
for job in market-backfill market-history chart-history chart-repair chart-daily; do
  install -m 644 "$APP_DIR/deploy/quantlab-$job.service" "$APP_DIR/deploy/quantlab-$job.timer" /etc/systemd/system/
done
install -m 644 "$APP_DIR/deploy/production/quantlab-maintain@.service" /etc/systemd/system/
for timer in "$APP_DIR"/deploy/production/quantlab-maintain-*.timer; do
  install -m 644 "$timer" /etc/systemd/system/
done
for service in backtest formula training; do
  mkdir -p "/etc/systemd/system/quantlab@$service.service.d"
  case "$service" in
    backtest) limit=320MiB; high=384M; max=512M;;
    formula) limit=160MiB; high=224M; max=320M;;
    training) limit=128MiB; high=192M; max=256M;;
  esac
  cat > "/etc/systemd/system/quantlab@$service.service.d/resources.conf" <<UNIT
[Service]
Environment=GOMEMLIMIT=$limit
MemoryHigh=$high
MemoryMax=$max
UNIT
done
mkdir -p /etc/systemd/system/quantlab@market.service.d
cat > /etc/systemd/system/quantlab@market.service.d/chart.conf <<'UNIT'
[Service]
EnvironmentFile=-/opt/quantlab/market-backfill.env
UNIT
systemctl daemon-reload
# Core tables are ready before read-only ranking and gateway start.
services=(market formula strategy backtest training user community notification ranking portfolio billing)
for service in "${services[@]}" gateway; do
  systemctl enable "quantlab@$service"
  systemctl restart "quantlab@$service"
  sleep 2
  systemctl is-active --quiet "quantlab@$service" || { journalctl -u "quantlab@$service" -n 25 --no-pager; exit 1; }
done
for attempt in $(seq 1 30); do
  if curl -fsS http://127.0.0.1:8000/healthz >/dev/null; then break; fi
  sleep 2
done
curl -fsS http://127.0.0.1:8000/healthz >/dev/null
# Verify every core RPC listener, not just the gateway process.
python3 - <<'PYPORT'
import socket,time
for port in (8082,8098,8084,8092,8104,8086,8096,8088,8102,8100,8094):
    for attempt in range(30):
        try:
            with socket.create_connection(('127.0.0.1',port),timeout=1): pass
            break
        except OSError:
            time.sleep(1)
    else:
        raise SystemExit('RPC port not ready: '+str(port))
PYPORT
# Verify the user/backtest RPCs through an actual gateway read.
curl -fsS http://127.0.0.1:8000/api/v1/dashboard/metrics | python3 -c 'import json,sys; r=json.load(sys.stdin); assert r["code"]==0 and "today_backtests" in r["data"], "dashboard RPC acceptance failed"'
# Publish a complete frontend directory via atomic symlink switch.
release=$(date +%Y%m%d%H%M%S)-$$
web_dir="/var/www/quantlab/releases/$release"
install -d -m 755 "$web_dir"
cp -R "$APP_DIR/web/." "$web_dir/"
chmod -R a+rX "$web_dir"
ln -s "$web_dir" /var/www/quantlab/current.next
mv -Tf /var/www/quantlab/current.next /var/www/quantlab/current
# The stock Ubuntu welcome site is the only default site removed.
rm -f /etc/nginx/sites-enabled/default
install -m 644 "$APP_DIR/deploy/production/nginx.conf" /etc/nginx/conf.d/quantlab.conf
nginx -t
systemctl enable --now nginx
systemctl reload nginx
curl -fsS http://127.0.0.1/healthz >/dev/null
curl -fsS -o /dev/null http://127.0.0.1/
if (( ${#market_timers[@]} > 0 )); then
  echo '==> Web/backend ready. Existing market timers will resume.'
else
  echo '==> Web/backend ready. Enable market timers after the first data acceptance.'
fi
echo 'Logs: journalctl -u quantlab@gateway -n 50 --no-pager'
