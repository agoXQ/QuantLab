#!/bin/bash
set -euo pipefail
umask 077
d=/private/tmp/qlq-r4-chart
cd /private/tmp/qlq-redesign-be-4128797780-test-01
test ! -e .git
test -x "$d/rpc.test"
test -x "$d/window.test"
grep -qx ANALYZE "$d/fixture.log"
cid=409f546e4f020c5e3f54ad6b51c6b9d3cf18f1ac0c1ffc260ae85c4d7597e1b6
test "$(docker inspect --format '{{.Id}} {{.State.Running}}' qlq-1229-r4-pg)" = "$cid true"
source /private/tmp/qlq-pg-r4.inkeV5/env
case "$QLQ_PREFIX" in postgres*://*@127.0.0.1:*|postgres*://*@localhost:*) ;; *) exit 31 ;; esac
test "$(docker port "$cid" 5432/tcp | grep '^127.0.0.1:')" = "127.0.0.1:${QLQ_PREFIX##*:}"
export GOPROXY=off DAOSHARE_API_KEY='' GIN_MODE=release BREADTH_V3=0
unset HTTP_PROXY HTTPS_PROXY ALL_PROXY http_proxy https_proxy all_proxy
test -z "$(lsof -nP -tiTCP:5191 -sTCP:LISTEN || :)"
BREADTH_E2E=1 BREADTH_TEST_DSN="$QLQ_PREFIX/breadth_test?sslmode=disable" "$d/rpc.test" -test.v -test.run '^TestBreadthFixtureRPC$' >/dev/null 2>&1 &
rpcpid=$!
stop_rpc() {
  if kill -0 "$rpcpid" 2>/dev/null; then kill -TERM "$rpcpid" 2>/dev/null || :; fi
  wait "$rpcpid" 2>/dev/null || :
  if ! lsof -nP -a -p "$rpcpid" -iTCP:5191 -sTCP:LISTEN; then echo "已停止本轮 RPC $rpcpid"; fi
}
trap stop_rpc EXIT
for i in $(seq 1 70); do
  kill -0 "$rpcpid" || exit 11
  if test "$(lsof -nP -tiTCP:5191 -sTCP:LISTEN || :)" = "$rpcpid"; then break; fi
  sleep 0.1
done
test "$(lsof -nP -tiTCP:5191 -sTCP:LISTEN || :)" = "$rpcpid"
lsof -nP -a -p "$rpcpid" -iTCP:5191 -sTCP:LISTEN
for r in 1 2 3; do
  echo "round $r"
  if CHART_WINDOW_HTTP=1 "$d/window.test" -test.v -test.run '^TestChartWindowHTTP$' >"$d/window-$r.log" 2>&1; then
    cat "$d/window-$r.log"
    exit 0
  fi
  tail -7 "$d/window-$r.log"
  sleep 1
done
exit 1

