#!/bin/bash
set -eu
while [[ ! -f end.monitor ]]; do
  now=$(date +%s)
  ps -axo pid=,rss=,%cpu=,comm= | awk -v n="$now" '$4 ~ /\/(base|candidate)\.test$/ {print n,$0}' >>app.tsv
  stats=$(docker exec ql-pressure-e090262-20261226 sh -c 'cat /sys/fs/cgroup/memory.current /sys/fs/cgroup/memory.peak; awk "/^anon |^file /{print \$2}" /sys/fs/cgroup/memory.stat; head -1 /sys/fs/cgroup/cpu.stat'| tr '\n' ' ')
  echo "$now $stats" >> db.tsv
  sleep 2
done
