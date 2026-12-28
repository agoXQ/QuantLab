# Read-only health, aggregate task and version checks. No production credentials in local output.
set -euo pipefail
pg=quantlab-production-postgresql-1
bt=quantlab@backtest.service
mcp=quantlab-mcp.service
route=/etc/nginx/conf.d/quantlab-mcp.conf
old_bt=db901f93ab3667cd1c2545d304443b9d68acc17b58f2b2448a1cab23140e7f01
old_mcp=984f41828b5c3068c06114558d3d36e49cfaa19ca5f5904d1b24537a94f02ad9
old_route=ba29205b046702ad557b5e9710adc41bb6b05c4850e5daf874c0cd26e8efb626
new_bt=08ca9fa4e21ff8f158410b0c0410ecb454bb4895a976402b6a9f7ae3b0a3f341
new_mcp=093ca87ec426a20e4851efeaa1690c734d52843bd5d6554e39c862757085de6c
new_route=30f69ed04de90abeedca5f12faea8813f4e4de780aabc926f18b5b9676fab877
migration=3c00258a6d73c6020496fc3cfdbc605329860ae58e689376e51c677de31907e7
hash_check(){ test "$(sha256sum "$1" |cut -d' ' -f1)" = "$2"; }
running(){
  local name=$1 unit=$2 expected=$3 pid
  systemctl is-active --quiet "$unit" || return 1
  pid=$(systemctl show "$unit" -p MainPID --value)
  test "$pid" -gt 1 && hash_check "/opt/quantlab/bin/$name" "$expected" && hash_check "/proc/$pid/exe" "$expected" || return 1
  echo "running $name $pid $expected"
}
db_read(){
  docker exec "$pg" psql -XqAt -U quantlab -d "$1" -v ON_ERROR_STOP=1 -c "BEGIN READ ONLY;SET LOCAL statement_timeout='5s';$2;ROLLBACK;"
}
idle_check(){
  local b m
  b=$(db_read quantlab_backtest "SELECT (SELECT count(*) FROM backtest_job WHERE status NOT IN ('COMPLETED','FAILED','CANCELLED')) + (SELECT count(*) FROM backtest_dispatch WHERE due IS NOT NULL OR lease_until>now()) + (SELECT count(*) FROM backtest_preflight WHERE expires_at>now() AND body IS NOT NULL AND command_id IS NULL)") || return 1
  m=$(db_read quantlab_mcp "SELECT (SELECT count(*) FROM mcp.operations WHERE due IS NOT NULL OR (state='awaiting_confirmation' AND expires_at>now())) + (SELECT count(*) FROM mcp.managed_inflight)") || return 1
  echo "backtest or unclaimed=$b mcp or settlement=$m"
  test "$b" = 0 && test "$m" = 0
}
public_check(){
  local host
  for host in 127.0.0.1:8000 127.0.0.1;do
    curl -q --max-time 6 -fsS -o /dev/null http://$host/healthz || return 1
  done
  curl -q --max-time 8 -fsS http://127.0.0.1/api/v1/dashboard/metrics | python3 -c 'import sys,json; d=json.load(sys.stdin);assert d.get("code")==0 and "today_backtests" in d["data"]' || return 1
  for host in http://127.0.0.1:8190 https://quantlab.wang; do
    curl -qfsS --max-time 8 "$host/.well-known/oauth-authorization-server" | python3 -c 'import sys,json;d=json.load(sys.stdin);assert d["issuer"].rstrip("/")== "https://quantlab.wang" and "refresh_token" in d["grant_types_supported"] and d["token_endpoint"].startswith("https://quantlab.wang/")' || return 1
    curl -qfsS --max-time 8 "$host/.well-known/oauth-protected-resource/mcp" | python3 -c 'import sys,json;d=json.load(sys.stdin);assert d["resource"]=="https://quantlab.wang/mcp" and "https://quantlab.wang" in d["authorization_servers"]' || return 1
    test "$(curl -qsS --max-time 8 -XPOST -o /dev/null -w '%{http_code}' "$host/mcp")" = 401 || return 1
  done
  echo 'health, metrics, OAuth discovery, protected resource and anonymous 401 verified'
}
rpc_probe(){
  local method="$1" headers
  headers=$(printf '\000\000\000\000\000' | curl -q --noproxy '*' --http2 --tlsv1.3 --resolve quantlab-backtest.internal:18104:127.0.0.1 --cacert /etc/quantlab-mcp/server-ca.crt --cert /etc/quantlab-mcp/mcp.crt --key /etc/quantlab-mcp/mcp.key --max-time 6 -sS -D - -o /dev/null -H 'Content-Type: application/grpc' -H 'TE: trailers' --data-binary @- "https://quantlab-backtest.internal:18104/backtest.BacktestService/$method" |tr -d '\r')
  echo "$method $(echo "$headers" |grep -Ei '^(HTTP/|grpc-status:)'|tr '\n' ' ')"
  grep -q '^HTTP/2 200' <<<"$headers" && grep -qi '^grpc-status: 7$' <<<"$headers"
}
