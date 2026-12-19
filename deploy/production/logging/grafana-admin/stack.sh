#!/bin/bash
# Run from grafana-admin after building FE and the Linux grafana_stack test binary.
set -euo pipefail
: "${FE:?absolute path to dist}" "${FIXTURE:?linux test binary}"
tmp=$(mktemp -d)
net=ql-test-$(basename "$tmp" | tr A-Z a-z)
echo "$tmp $net"
cleanup(){
  docker rm -f "$net-web" "$net-gf" "$net-loki" "$net-prom" >/dev/null 2>&1 || true
  docker network rm "$net" >/dev/null || true
  python3 -c 'import shutil,sys;shutil.rmtree(sys.argv[1])' "$tmp"
}
trap cleanup EXIT
docker network create "$net" >/dev/null
run(){ docker run -d --network "$net" "$@" >/dev/null; }
run -p 127.0.0.1::3100 --name "$net-loki" --network-alias loki grafana/loki:3.7.0
run --name "$net-prom" --network-alias prometheus prom/prometheus:v3.13.7
mkdir -p "$tmp/conf" "$tmp/grafana-admin/generated" "$tmp/grafana-admin/generated/dashboards" "$tmp/grafana-admin/generated/datasources"
cp provision.py "$tmp/grafana-admin/"
cp -R ../provisioning "$tmp/"
cp -R ../provisioning/{dashboards,datasources} "$tmp/grafana-admin/generated/"
openssl rand -hex 24 > "$tmp/password"
chmod 644 "$tmp/password"
openssl req -x509 -newkey rsa:2048 -nodes -keyout "$tmp/key" -out "$tmp/cert" -subj '/CN=quantlab.localhost' -days 1 2>/dev/null
echo 'server {listen 443 ssl; ssl_certificate /cert; ssl_certificate_key /key; return 503;}' > "$tmp/conf/test.conf"
run --name "$net-web"  -p 127.0.0.1::443 -v "$tmp/conf:/etc/nginx/conf.d:ro" -v "$tmp/key:/key:ro" -v "$tmp/cert:/cert:ro" -v "$FE:/site:ro" -v "$FIXTURE:/fixture:ro" nginx:alpine
port=$(docker port "$net-web" 443 | cut -d: -f2)
ip=$(docker inspect -f '{{range .NetworkSettings.Networks}}{{.IPAddress}}{{end}}' "$net-web")
export TEST_ORIGIN=https://quantlab.localhost:$port
docker exec -d -e TEST_ORIGIN -e QL_DISPOSABLE=yes -e GIN_MODE=release "$net-web" /fixture -test.run TestNativeStack -test.timeout 20m
sed -e "s|quantlab.wang|quantlab.localhost:$port|g" -e "s|!= grafana.quantlab.localhost:$port|!= grafana.quantlab.localhost|" -e "s|server_name .*|server_name grafana.quantlab.localhost;|" -e "s|ssl_certificate .*|ssl_certificate /cert;|" -e "s|ssl_certificate_key .*|ssl_certificate_key /key;|" -e "s/127.0.0.1:13000/grafana:3000/" -e "s|~\^.*|~^[A-Z]+:https://grafana\\\\.quantlab\\\\.localhost:$port$ 1;|" grafana.conf > "$tmp/site"
cat >> "$tmp/site" <<'NGINX'
server {
 listen 443 ssl;
 server_name quantlab.localhost;
 ssl_certificate /cert;
 ssl_certificate_key /key;
 location / {root /site; try_files $uri /index.html;}
 location ~ ^/(fixture|api/) {proxy_pass http://127.0.0.1:18082;}
}
NGINX
run --name "$net-gf" --network-alias grafana -p 127.0.0.1::3000 --env-file proxy.env -e GF_AUTH_PROXY_WHITELIST="$ip" -e GF_SERVER_ROOT_URL="https://grafana.quantlab.localhost:$port/" -e GF_SECURITY_ADMIN_USER=quantlab-ops -e GF_SECURITY_ADMIN_PASSWORD__FILE=/password -v "$tmp/password:/password:ro" -v "$tmp/grafana-admin/generated:/etc/grafana/provisioning:ro" -v "$PWD/../dashboards:/var/lib/grafana/provisioned:ro" grafana/grafana:13.4.0
export QL_GRAFANA_PORT=$(docker port "$net-gf" 3000 | cut -d: -f2)
ready(){
 QL_GRAFANA_PORT=$(docker port "$net-gf" 3000 | cut -d: -f2)
 for i in {1..60}; do
 if curl -fs "http://127.0.0.1:$QL_GRAFANA_PORT/api/health" >/dev/null; then return; fi
 sleep 1
 done
 docker logs "$net-gf" 2>&1 | tail -10
 exit 1
}
ready
QL_GRAFANA_SECRET="$tmp/password" QUANTLAB_GRAFANA_EDITOR_IDS=7,8 python3 "$tmp/grafana-admin/provision.py"
mv "$tmp/grafana-admin/generated/alerting" "$tmp/disabled"
docker restart "$net-gf"
ready
cp "$tmp/site" "$tmp/conf/test.conf"
docker exec "$net-web" nginx -t
docker exec "$net-web" nginx -s reload
sleep 3
docker port "$net-web"
docker exec "$net-web" ps | grep fixture || true
curl --noproxy '*' --resolve "quantlab.localhost:$port:127.0.0.1" -ksS -o /dev/null -w 'fixture %{http_code}\n' "$TEST_ORIGIN/fixture" || true
loki=$(docker port "$net-loki" 3100 | cut -d: -f2)
for i in {1..60}; do
  if curl --noproxy '*' -fs "http://127.0.0.1:$loki/ready" >/dev/null; then break; fi
  sleep 1
done
python3 - "$loki" <<'PUSH'
import http.client, json, time, sys
c = http.client.HTTPConnection('127.0.0.1', int(sys.argv[1]), timeout=5)
payload = {"streams":[{"stream":{"unit":"quantlab@backtest.service"},"values":[[str(time.time_ns()),"diagnostic_id=00000000-1234-4567-8900-000000000007 formula=sentinel_secret_token"]]}]}
c.request("POST","/loki/api/v1/push",json.dumps(payload),{"Content-Type":"application/json"})
assert c.getresponse().status==204
c.close()
PUSH
if ! node stack.mjs; then
  docker logs "$net-web" 2>&1 | tail -10
  docker logs "$net-gf" 2>&1 | grep 'status=' | tail -4 | cut -c1-175 || true

  exit 1
fi
docker stats --no-stream --format '{{.Name}} {{.MemUsage}} {{.CPUPerc}}' "$net-web" "$net-gf"
docker restart "$net-gf"
ready
node stack.mjs persisted
# Roll back the public route only. Verify the private admin and persisted dashboard.
mv "$tmp/conf/test.conf" "$tmp/disabled-site"
echo 'server {listen 443 ssl; ssl_certificate /cert; ssl_certificate_key /key; return 503;}' > "$tmp/conf/rollback.conf"
docker exec "$net-web" nginx -s reload
sleep 2
test "$(curl --noproxy '*' -ks -o /dev/null -w '%{http_code}' "https://127.0.0.1:$port/api/user")" = 503
PYTHONDONTWRITEBYTECODE=1 QL_GRAFANA_SECRET="$tmp/password" python3 - <<'END'
from provision import api
assert api("user")["login"] == "quantlab-ops"
assert api("dashboards/uid/quantlab-logs")["dashboard"]["uid"] == "quantlab-logs"
print("PASS route rollback and private admin")
END
