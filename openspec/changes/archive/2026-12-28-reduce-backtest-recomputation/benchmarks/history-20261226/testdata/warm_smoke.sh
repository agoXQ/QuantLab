#!/bin/bash
set -euo pipefail
D=$PWD
server=$(cat server)
name=$1
v=$2
work=$3
export PRESS_CODES=$D/$4
export PRESS_SIZE=$(wc -l <"$PRESS_CODES"|tr -d ' ')
export PRESS_SHA=$(shasum -a 256 input.json|cut -d' ' -f1)
export PRESS_FROM=2021-01-01 PRESS_TO=${5:-2021-05-31} PRESS_QUALITY=strict PRESS_PROFILE=diagnostic
export REPLAY_WORKLOAD="$work" REPLAY_STATE=warm
if [[ $v == a* ]];then export REPLAY_VERSION=base;else export REPLAY_VERSION=candidate; fi
export GOMAXPROCS=6 GOMEMLIMIT=2600MiB GOGC=100
export PRESS_QUOTES="$server/quotes?sslmode=disable" MCP_TEST_DSN="$server/$name?sslmode=disable"
docker exec ql-real-history-20261226 createdb -U press "$name"
printf '0 0\n1 1\n2 2\n' | "$D/$v/worker.test" -test.v -test.run '^TestReplayServiceBench$' -test.timeout=10m >"$D/$name.log" 2>&1 || { tail -10 "$D/$name.log" |cut -c1-250;exit 1; }
tail -2 "$D/$name.log"
