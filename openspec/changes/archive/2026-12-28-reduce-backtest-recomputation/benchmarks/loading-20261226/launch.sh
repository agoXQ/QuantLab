#!/bin/bash
set -euo pipefail
n=$1
version=$2
size=$3
from=$4
to=$5
work=$6
rounds=$7
order=$8
[[ "$n" =~ ^[a-z0-9_]+$ ]]
[[ "$version" == base || "$version" == candidate ]]
[[ ! -f "$n.log" ]]
container=ql-load-e090262-20261226
url=$(cat server)
export PRESS_SHA=$(cut -d' ' -f1 input.sha)
export PRESS_SIZE=$size PRESS_FROM=$from PRESS_TO=$to
export REPLAY_WORKLOAD="$work" REPLAY_STATE=cold REPLAY_VERSION="$version"
export GOMEMLIMIT=2600MiB GOMAXPROCS=6 GOGC=100
export PRESS_QUOTES="$url/quotes?sslmode=disable" MCP_TEST_DSN="$url/$n?sslmode=disable"
docker exec "$container" createdb -U press "$n"
if ((rounds>1));then export REPLAY_STATE=warm;fi
echo "start $(date -u +%FT%TZ) $*" |tee "$n.log"
{ if ((rounds>1)); then echo '0 0'; fi; for ((i=1;i<=rounds;i++)); do echo "$i $order";done; } | /usr/bin/time -l "./${VARIANT:-ref}.test" -test.v -test.run '^TestReplayServiceBench$' -test.timeout=55m 2>&1 |tee -a "$n.log"
echo "finish $(date -u +%FT%TZ)"|tee -a "$n.log"
