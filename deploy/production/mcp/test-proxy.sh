#!/bin/sh
set -eu
cd "$(dirname "$0")"
tmp=$(mktemp -d)
container=
cleanup() {
    if [ -n "$container" ]; then docker stop "$container" >/dev/null; fi
    rm -rf "$tmp"
}
trap cleanup EXIT
sh certs.sh "$tmp/pki"
cat > "$tmp/default.conf" <<'CONF'
server {
    listen 80;
    listen 8443 ssl;
    ssl_certificate /etc/quantlab-mcp/user.crt;
    ssl_certificate_key /etc/quantlab-mcp/user.key;
    root /usr/share/nginx/html;
    include /etc/quantlab-mcp/public.inc;
}
server {
    listen 127.0.0.1:8190;
    location = /mcp { return 200 "$http_host"; }
    location / { return 200 "upstream"; }
}
CONF
cp public.inc "$tmp/pki"
# Publish test listeners only on a random loopback port on the Docker host.
sed 's/listen 127.0.0.1:/listen /' internal.conf >> "$tmp/default.conf"
container=$(docker run -d --rm -p 127.0.0.1::80 -p 127.0.0.1::8443 -p 127.0.0.1::18101 \
    -v "$tmp/pki:/etc/quantlab-mcp:ro" -v "$tmp/default.conf:/etc/nginx/conf.d/default.conf:ro" \
    "${NGINX_IMAGE:-nginx:1.28-alpine}")
docker exec "$container" nginx -t
web=http://$(docker port "$container" 80)
port=$(docker port "$container" 18101 | cut -d: -f2)
tls=$(docker port "$container" 8443 | cut -d: -f2)
request() {
    path=$1; shift
    curl -sS --max-time 5 --noproxy '*' --cacert "$tmp/pki/server-ca.crt" \
        --resolve "quantlab-user.internal:$tls:127.0.0.1" "$@" "https://quantlab-user.internal:$tls/$path"
}
site() { request "$@" -H 'Host: quantlab.wang' -f; }
site mcp --retry 4 --retry-connrefused -H 'Accept: text/html' | grep -q 'Welcome to nginx'
site mcp/authorize/test | grep -q 'Welcome to nginx'
for path in oauth/authorize .well-known/oauth-authorization-server .well-known/oauth-protected-resource/mcp; do
    test "$(site "$path")" = upstream
done
# Both initial and session requests must reach the loopback SDK with its own Host.
failed=0
check() {
    if [ "$1" != "$2" ]; then echo "Expected $1, got $2 ($3)" >&2; failed=1; fi
}
check 127.0.0.1:8190 "$(site mcp -X POST -H 'Accept: text/html')" initialize
check 127.0.0.1:8190 "$(site mcp -X POST -H 'Mcp-Session-Id: test')" session
check 403 "$(request mcp -H 'Host: other.invalid' -o /dev/null -w '%{http_code}')" domain
check 403 "$(curl --noproxy '*' -sS -H 'Host: quantlab.wang' -o /dev/null -w '%{http_code}' "$web/mcp")" plaintext
test "$failed" = 0
cd "$tmp/pki"
probe() {
    path=$1; shift
    curl --http1.1 -sS --max-time 5 --noproxy '*' --cacert server-ca.crt --resolve "quantlab-user.internal:$port:127.0.0.1" \
      -o /dev/null -w '%{http_code}' "$@" "https://quantlab-user.internal:$port/user.UserService/$path"
}
test "$(probe GetUser)" = 400
test "$(probe GetUser --cert gateway.crt --key gateway.key)" = 400
test "$(probe Register --cert mcp.crt --key mcp.key)" = 403
# The user gRPC service is deliberately absent. Only an allowed RPC reaches it.
test "$(probe GetUser --cert mcp.crt --key mcp.key)" = 502
echo 'proxy tests passed'
