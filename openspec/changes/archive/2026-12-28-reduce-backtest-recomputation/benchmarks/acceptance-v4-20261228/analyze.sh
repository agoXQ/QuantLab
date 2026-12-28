#!/bin/bash
# Out-of-band diagnosis only in the earlier warm result databases. No replay during this measurement.
set -euo pipefail
test "$PG4" = ql-bt-approval-v4-20261228
test "$(docker inspect --format '{{.Id}}' "$PG4")" = "$(cat "$E/container.id")"
grep ' COMPLETE isolated$' isolated.log >/dev/null
docker exec -i "$PG4" bash -se <<'SH'
set -euo pipefail
echo 'time,db,rep,table,pid,rss_anon_kib,cgroup_anon_bytes,shmem_bytes'
for db in b4_formal_36 b4_increment_36;do
(
  coproc SERVER { psql -qAXt -U press -d "$db" -v ON_ERROR_STOP=1; }
  server=$SERVER_PID
  echo 'SELECT pg_backend_pid();' >&"${SERVER[1]}"
  read -r pid <&"${SERVER[0]}"
  [[ "$pid" =~ ^[0-9]+$ ]]
  sample(){
    local field amount rest anon rss shm
    while read -r field amount rest;do
      if [[ "$field" == 'RssAnon:' ]]; then rss=$amount;break;fi
    done <"/proc/$pid/status"
    while read -r field amount rest;do
      case "$field" in
        anon) anon=$amount ;;
        shmem) shm=$amount; break ;;
      esac
    done </sys/fs/cgroup/memory.stat
    echo "$EPOCHREALTIME,$db,$i,$1,$pid,$rss,$anon,$shm"
  }
  for i in 1 2 3; do
    sample idle
    for t in backtest_order backtest_portfolio_snapshot backtest_explain_log; do
      printf "ANALYZE public.%s;\nSELECT 'completed';\n" "$t" >&"${SERVER[1]}"
      limit=$((SECONDS+15))
      while true;do
        test "$SECONDS" -lt "$limit" || { echo "timeout $t" >&2;exit 1; }
        sample "$t"
        if read -r -t 0 -u "${SERVER[0]}";then
          read -r -t 3 -u "${SERVER[0]}" response
          test "$response" = completed || { echo "unexpected reply $response" >&2;exit 1; }
          break
        else
          sleep 0.01
        fi
      done
    done
    sample ready
  done
  echo '\q' >&"${SERVER[1]}"
  wait "$server"
)
done
SH
