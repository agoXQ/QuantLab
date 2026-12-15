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
    root /usr/share/nginx/html;
    include /etc/quantlab-mcp/public.inc;
}
server {
    listen 127.0.0.1:8190;
    location / { return 200 "upstream"; }
}
CONF
cp public.inc "$tmp/pki"
# Publish test listeners only on a random loopback port on the Docker host.
sed 's/listen 127.0.0.1:/listen /' internal.conf >> "$tmp/default.conf"
container=$(docker run -d --rm -p 127.0.0.1::80 -p 127.0.0.1::18101 \
    -v "$tmp/pki:/etc/quantlab-mcp:ro" -v "$tmp/default.conf:/etc/nginx/conf.d/default.conf:ro" \
    "${NGINX_IMAGE:-nginx:1.28-alpine}")
docker exec "$container" nginx -t
web=http://$(docker port "$container" 80)
port=$(docker port "$container" 18101 | cut -d: -f2)
curl -fsS --retry 4 --retry-connrefused -H 'Accept: text/html' "$web/mcp" | grep -q 'Welcome to nginx'
curl -fsS "$web/mcp/authorize/test" | grep -q 'Welcome to nginx'
for path in mcp oauth/authorize .well-known/oauth-authorization-server .well-known/oauth-protected-resource/mcp; do
    test "$(curl -fsS "$web/$path")" = upstream
done
test "$(curl -fsS -X POST -H 'Accept: text/html' "$web/mcp")" = upstream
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
