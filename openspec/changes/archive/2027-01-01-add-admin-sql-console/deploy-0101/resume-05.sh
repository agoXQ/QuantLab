#!/usr/bin/env bash
# Use only as a child of guard.py. Do not rerun after a partial attempt.
set -Eeuo pipefail
umask 077
export PATH=/usr/sbin:/usr/bin:/sbin:/bin
batch=sql-0b46dae-da55eb1-04
prepared=sql-b95e7d9-dd67624-01
prior=/opt/quantlab/$prepared
test "$PWD" = "/opt/quantlab/$batch"
test "$(hostname -s)" = VM-0-11-ubuntu
exec </dev/null
marker() { echo "$(date -Is) $*" | tee -a "$PWD/progress-05"; }
waited=${PRIOR_WAIT:-0}
commission() {
  marker "$1"
  local output rc
  if [[ "$1" == stop ]]; then python3 -IBu commission.py "$1" "$batch" "${@:2}"; return; fi
  while :; do
    if output=$(trap - ERR; python3 -IBu commission.py "$1" "$batch" "${@:2}" 2>&1); then
       echo "$output"; return 0
    else
       rc=$?
       if [[ "$output" != "STOP $1 Refused busy" || -f /opt/quantlab/backups/sql-edge-$batch/intent || $((waited+10)) -gt 600 ]]; then
          echo "$output" >&2; return "$rc"
       fi
       marker "busy before $1 validation, waiting"
       sleep 10
       waited=$((waited+10))
    fi
  done
}
pgedge() { marker "pg $1"; python3 -IBu - "$1" "$prepared" --lock-fds 7 8 9 "${@:2}" < "$prior/pg-edge.src"; }
roles() { marker "roles $1"; python3 -IBu login.py "$1" "$prepared" --plan "$prior/plan.json" --lock-fds 7 8 9; }
gateway() {
  marker "gateway $1"
  local extra=(--lock-fds 7 8 9)
  if [[ "$1" == preflight || "$1" == stage ]];then extra+=(--package "$PWD/backend.tar.gz");fi
  python3 -IBu edge-host.py "$1" "$batch" --backend 0b46dae025350e5fdd473d9364a44a33961b19ad --frontend da55eb1bf177328e5d425777e4694ff3604eac66 \
   --sha256 fb9545cceb478f76d8ea2d8d857e13962c3a51f4876b8820d879400336c13dfd "${extra[@]}"
}
website() {
  marker "web $1"
  python3 -IBu web-host.py "$1" "$batch" --package "$PWD/web.tar.gz" \
   --sha256 60273ce0f71ba26d19898a34de4312ae3c26d912c66b26db3d852db16b55ef72 --lock-fds 7 8 9
}
smoke() { marker "smoke $1"; python3 -IBu smoke.py "$1"; }
check_instance() {
  local id
  id="$(cat "instance-$1")"
  test "$(docker inspect -f '{{.State.Running}}:{{.RestartCount}}' "$id")" = true:0
  pgedge check --executor-id "$id"
}
verify_empty() {
  local n
  n="$(docker exec -e PGOPTIONS='-c default_transaction_read_only=on -c statement_timeout=3000' \
   quantlab-production-postgresql-1 psql -XAtqw -v ON_ERROR_STOP=1 -U quantlab -d ql_console_control \
   -c "SELECT count(*) FROM ql_console.intent WHERE state IN ('PREVIEWED','EXECUTING','UNKNOWN')")"
  test "$n" = 0
}
recover() {
  trap - ERR
  marker "STOP line=$1"
  if test -f "/opt/quantlab/backups/sql-edge-$batch/intent"; then
     if grep -qsFx 'QUANTLAB_SQL_ENABLED=true' /etc/quantlab/sql-console/gateway.env; then
         gateway close || exit 31
     fi
     if test "$(readlink -ef /var/www/quantlab/current)" = "/var/www/quantlab/releases/$batch"; then
         website rollback || exit 32
     fi
     verify_empty || { marker pending_keep_executor; exit 33; }
     if docker inspect --type=container quantlab-sql-console >/dev/null 2>&1; then
       for mode in write read cold; do
          if test -f "instance-$mode"; then commission stop "$mode" || exit 34; break; fi
       done
     fi
     gateway rollback || exit 35
     smoke old || exit 36
     marker 'old web and gateway confirmed'
  fi
  exit 1
}
test ! -e progress-05
trap 'recover "$LINENO"' ERR
marker "continuation sql-0b46dae-da55eb1-05 of $batch"
smoke old
pgedge check
gateway preflight
commission ready
commission verify
commission ready
commission cold
check_instance cold
commission verify
roles read
commission read
check_instance read
commission ready
gateway stage
smoke closed
website switch
website check
smoke closed
commission ready
gateway enable
smoke open
check_instance read
gateway close
smoke closed
verify_empty
commission ready
roles write
commission write
check_instance write
website check
gateway enable
smoke open
sleep 12
check_instance write
gateway status
smoke open
commission ready
marker "success sql-0b46dae-da55eb1-05"

