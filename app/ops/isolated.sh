#!/bin/sh
set -eu
cd "$(dirname "$0")/../.."
loki=$(docker run --rm -d -p 127.0.0.1::3100 -v "$PWD/deploy/production/logging/loki.yaml:/etc/loki/test.yaml:ro" grafana/loki:3.7.0 -config.file=/etc/loki/test.yaml -querier.query-ingesters-within=48h)
prom=''
cleanup(){ docker stop -t 2 "$loki" >/dev/null; if [ -n "$prom" ]; then docker stop -t 2 "$prom" >/dev/null; fi; }
trap cleanup EXIT
prom=$(docker run --rm -d -p 127.0.0.1::9090 prom/prometheus:v3.13.7)
export TEST_LOKI="http://$(docker port "$loki" 3100/tcp)"
export TEST_PROM="http://$(docker port "$prom" 9090/tcp)"
for url in "$TEST_LOKI/ready" "$TEST_PROM/-/ready"; do
 n=0
 until curl -fs "$url" >/dev/null; do n=$((n+1)); [ "$n" -lt 90 ] || exit 1; sleep 1; done
done
go test -count=1 -tags integration -v ./app/ops -run TestLive
if [ -n "${OPS_FE:-}" ]; then go test -count=1 -tags integration -v ./app/gateway/interfaces/handler -run "^TestOpsBrowser$"; fi
for id in "$loki" "$prom"; do
 if docker logs "$id" 2>&1 | grep -q QL_TEST_PRIVATE_5bc9; then echo 'search term leaked'; exit 1; fi
done
