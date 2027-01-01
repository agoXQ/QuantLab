#!/usr/bin/env bash
# Use only as a child of guard.py. Do not rerun after a partial attempt.
set -Eeuo pipefail
umask 077
export PATH=/usr/sbin:/usr/bin:/sbin:/bin
batch=sql-b95e7d9-dd67624-01
test "$PWD" = "/opt/quantlab/$batch"
test "$(hostname -s)" = VM-0-11-ubuntu
exec </dev/null
marker() { echo "$(date -Is) $*" | tee -a "$PWD/progress"; }
commission() { marker "$1"; python3 -IBu commission.py "$1" "$batch" "${@:2}"; }
pgedge() { marker "pg $1"; python3 -IBu - "$1" "$batch" --lock-fds 7 8 9 "${@:2}" < pg-edge.src; }
roles() { marker "roles $1"; python3 -IBu enable-roles.py "$1" "$batch" --plan "$PWD/plan.json" --lock-fds 7 8 9; }
gateway() {
  marker "gateway $1"
  local extra=()
  if [[ "$1" == preflight || "$1" == stage ]];then extra=(--package "$PWD/backend.tar.gz");fi
  python3 -IBu edge-host.py "$1" "$batch" --backend b95e7d911dce5a107230235fe517467df36ac81b --frontend dd67624d700c62cc665c360f60bd5bc19294ddf5 \
   --sha256 7862771125f5e0e439d2ca3933248d8ea59342b88e34cf99d9959616ec1990be "${extra[@]}" --lock-fds 7 8 9
}
website() {
  marker "web $1"
  python3 -IBu web-host.py "$1" "$batch" --package "$PWD/web.tar.gz" \
   --sha256 9202d496acd18ac6a6fd087faba342e0ecb4baef26f5c026c5c15612ad242d22 --lock-fds 7 8 9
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
test ! -e progress
trap 'recover "$LINENO"' ERR
marker "starting $batch"
commission preflight
smoke old
website stage
commission identity
gateway preflight
pgedge preflight
commission ready
pgedge apply
pgedge check
smoke old
commission initial
commission verify
commission targets
commission cold
check_instance cold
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
verify_empty
commission ready
roles write
commission write
check_instance write
website check
smoke open
sleep 12
check_instance write
gateway status
smoke open
commission ready
marker "success $batch"

