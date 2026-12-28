#!/bin/bash
set -eu
cd /sys/fs/cgroup
shopt -s nullglob
while IFS= read -r key; do
 if [ "$key" = "bye" ]; then exit; fi
 usage=0; user=0; system=0; n=0; thr=0
 while read -r k v;do case "$k" in
  usage_usec) usage=$v;;user_usec) user=$v;; system_usec) system=$v;; nr_throttled) n=$v;; throttled_usec) thr=$v;;
 esac;done < cpu.stat
 while read -r k v;do case "$k" in anon) a=$v;; file) f=$v;; shmem) shm=$v;; esac;done < memory.stat
 while read -r k v;do case "$k" in oom_kill) oom=$v;; esac;done < memory.events
 bytes=0
 files=("$PGDATA"/base/pgsql_tmp/pgsql_tmp*)
 if ((${#files[@]}));then
  while read -r v; do bytes=$((bytes+v));done < <(stat -c '%s' "${files[@]}" 2>/dev/null || true)
 fi
 echo "$usage $user $system $n $thr $(<memory.current) $a $f $shm $oom $bytes"
done
