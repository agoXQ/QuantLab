# Concatenate after observe.sh, read only explicit phase confirmations over stdin.
umask 077
test "$(hostname)" = VM-0-11-ubuntu
test "$(uname -m)" = x86_64
test "$(id -u)" = 0
dir=/opt/quantlab/backups/bt-3172430-20261228-01
bin=/opt/quantlab/bin
attempt=bt-3172430-20261228-01
archive=2b095cda60e74e73153b6c7e80d9264b37d255d99bd16456365ca35af84fcbbb
confirm(){
  local answer
  echo "$1"
  read -t 600 -r answer
  test "$answer" = "$2"
}
verify_before(){
  running backtest "$bt" "$old_bt"
  running mcp "$mcp" "$old_mcp"
  hash_check "$route" "$old_route"
  test "$(db_read quantlab_backtest "SELECT count(*) FROM information_schema.columns WHERE table_name='backtest_preflight' AND column_name='delivery'")" = 0
  test "$(db_read quantlab_backtest "SELECT to_regclass('public.backtest_command_receipt') IS NOT NULL AND to_regclass('public.backtest_preflight') IS NOT NULL")" = t
  test "$(df -B1 --output=avail /opt/quantlab |tail -1)" -gt 3221225472
  idle_check
}
schema_check(){
  test "$(db_read quantlab_backtest "SELECT count(*) FROM information_schema.columns WHERE table_schema='public' AND table_name='backtest_preflight' AND column_name='delivery' AND is_nullable='NO' AND data_type='smallint' AND column_default LIKE '0%'")" = 1
  test "$(db_read quantlab_backtest "SELECT count(*) FROM pg_index i JOIN pg_class c ON c.oid=i.indexrelid WHERE i.indisvalid AND i.indisready AND i.indpred IS NOT NULL AND c.relname IN ('backtest_preflight_unclaimed','backtest_receipt_created_job')")" = 2
  echo 'delivery and two valid partial indexes verified'
}
stage_file(){
  local src=$1 dst=$2 digest=$3 mode=$4 tmp
  tmp="$dst.$attempt.tmp"
  test ! -e "$tmp" && test ! -L "$tmp" || return 1
  install -m "$mode" -o root -g root "$src" "$tmp" || return 1
  hash_check "$tmp" "$digest" || return 1
  mv -T "$tmp" "$dst" || return 1
  hash_check "$dst" "$digest"
}
ready(){
  local name=$1 unit=$2 hash=$3
  for i in {1..35}; do
    if running "$name" "$unit" "$hash" >/dev/null; then
      if test "$name" = backtest;then
        if rpc_probe Preflight >/dev/null 2>&1;then return 0;fi
      elif curl -qfsS --max-time 2 -o /dev/null http://127.0.0.1:8190/.well-known/oauth-authorization-server 2>/dev/null;then return 0;fi
    fi
    sleep 1
  done
  return 1
}
backup_check(){
  (cd "$dir" && sha256sum -c original.sha >/dev/null) || return 1
  hash_check "$dir/backtest" "$old_bt" && hash_check "$dir/mcp" "$old_mcp" && hash_check "$dir/internal.conf" "$old_route"
}
recover(){
  echo "HALTED $phase $(date -Is)"
  if test "$changed" = 0;then echo 'no service switched';return 0;fi
  backup_check || return 1
  idle_check || return 1
  if hash_check "$bin/mcp" "$new_mcp";then
    stage_file "$dir/mcp" "$bin/mcp" "$old_mcp" 755 || return 1
    systemctl restart "$mcp" && ready mcp "$mcp" "$old_mcp" || return 1
  fi
  running mcp "$mcp" "$old_mcp" || return 1
  # Refuse bare rollback if fresh previews, jobs or compaction may need a new reader.
  idle_check || return 1
  test "$(db_read quantlab_backtest "SELECT count(*) FROM backtest_preflight WHERE delivery<>0")" = 0 || return 1
  test "$(db_read quantlab_backtest 'SELECT count(*) FROM backtest_job')" = "$total_jobs" || return 1
  if hash_check "$route" "$new_route";then
    stage_file "$dir/internal.conf" "$route" "$old_route" 644 && nginx -t && systemctl reload nginx || return 1
  fi
  hash_check "$route" "$old_route" || return 1
  if hash_check "$bin/backtest" "$new_bt";then
    stage_file "$dir/backtest" "$bin/backtest" "$old_bt" 755 || return 1
    systemctl restart "$bt" && ready backtest "$bt" "$old_bt" || return 1
  fi
  running backtest "$bt" "$old_bt" && rpc_probe Preflight && public_check || return 1
  echo 'RECOVERED verified original services, no DB restore, additive migration retained'
}
exec 8<>/run/quantlab-install.lock
flock -n 8
exec 9<>/run/quantlab-release.lock
flock -n 9
date -Is
test ! -e "$dir"
verify_before
public_check
rpc_probe Preflight
nginx -t
confirm LOCKED_BASELINE BACKUP
verify_before
phase=backup
changed=0
trap 'rc=$?; if test "$rc" -ne 0; then recover || echo "STOP retained compatible services, requires inspection";fi' EXIT
install -d -m 700 "$dir"
cd "$dir"
df -B1 /opt/quantlab
cp -p "$bin/backtest" "$dir/backtest"
cp -p "$bin/mcp" "$dir/mcp"
cp -p "$route" "$dir/internal.conf"
tar -C /etc/systemd/system -cf units.tar quantlab@.service quantlab@backtest.service.d quantlab-mcp.service quantlab-mcp.service.d
tar -tf units.tar >/dev/null
systemctl list-timers 'quantlab-*' --no-pager --all >timers.before
systemctl list-units 'quantlab*' --no-pager --all --type=service >services.before
for db in quantlab_backtest quantlab_mcp;do
  docker exec "$pg" pg_dump --lock-wait-timeout=4s -Fc -U quantlab -d "$db" >"$dir/$db.dump"
  test -s "$dir/$db.dump"
  docker exec -i "$pg" pg_restore --list <"$dir/$db.dump" >"$dir/$db.list"
  if test "$db" = quantlab_backtest;then grep -q 'TABLE DATA public backtest_job ' "$dir/$db.list";else grep -q 'TABLE DATA mcp operations ' "$dir/$db.list";fi
  docker exec -i "$pg" pg_restore --exit-on-error --file=/dev/null <"$dir/$db.dump"
  echo "pg_dump and full archive read verified $db $(stat -c %s "$dir/$db.dump")"
done
sha256sum backtest mcp internal.conf units.tar *.dump >original.sha
backup_check
echo "backup verified $dir"
confirm BACKUP_OK STAGED
phase=package
hash_check "$dir/release.tar" "$archive"
mkdir unpack
tar --no-same-owner -xf release.tar -C unpack
hash_check unpack/dist/backtest "$new_bt"
hash_check unpack/dist/mcp "$new_mcp"
hash_check unpack/deploy/production/mcp/internal.conf "$new_route"
hash_check unpack/app/backtest/migrations/0006_preflight_delivery.sql "$migration"
test "$(find unpack -type f |wc -l)" -eq 4
verify_before
backup_check
confirm STAGED_OK SWITCH
verify_before
total_jobs=$(db_read quantlab_backtest 'SELECT count(*) FROM backtest_job')
started=$(date -Is)
phase=migrate
docker exec -i "$pg" psql -XqAt -v ON_ERROR_STOP=1 -1 -U quantlab -d quantlab_backtest -c "SET LOCAL statement_timeout='30s';SET LOCAL lock_timeout='3s';" -f - <unpack/app/backtest/migrations/0006_preflight_delivery.sql
schema_check
test "$(db_read quantlab_backtest "SELECT count(*) FROM backtest_preflight WHERE delivery IS DISTINCT FROM 0")" = 0
idle_check
running backtest "$bt" "$old_bt"
phase=backtest
changed=1
stage_file "$dir/unpack/dist/backtest" "$bin/backtest" "$new_bt" 755
systemctl restart "$bt"
ready backtest "$bt" "$new_bt"
running backtest "$bt" "$new_bt"
rpc_probe Preflight
schema_check
phase=nginx
hash_check "$route" "$old_route"
stage_file "$dir/unpack/deploy/production/mcp/internal.conf" "$route" "$new_route" 644
nginx -t
systemctl reload nginx
sleep 2
for method in Preflight PreflightBatch AcknowledgePreview;do rpc_probe "$method";done
idle_check
running mcp "$mcp" "$old_mcp"
phase=mcp
stage_file "$dir/unpack/dist/mcp" "$bin/mcp" "$new_mcp" 755
systemctl restart "$mcp"
ready mcp "$mcp" "$new_mcp"
phase=verify
running mcp "$mcp" "$new_mcp"
public_check
sleep 12
running backtest "$bt" "$new_bt"
running mcp "$mcp" "$new_mcp"
for method in Preflight PreflightBatch AcknowledgePreview;do rpc_probe "$method";done
schema_check
hash_check "$route" "$new_route"
public_check
systemctl list-timers 'quantlab-*' --no-pager --all >timers.after
systemctl list-units 'quantlab*' --no-pager --all --type=service >services.after
for unit in "$bt" "$mcp";do
  systemctl show "$unit" -p MemoryCurrent -p NRestarts -p ActiveState -p MainPID
  test "$(systemctl show "$unit" -p NRestarts --value)" = 0
  failures=$(journalctl -u "$unit" --since "$started" --no-pager -o cat | awk 'BEGIN{n=0} /panic:|fatal error:|failed to (connect|migrate)|migration failed|Failed with result|out of memory|Failed to start/{n++} END{print n}')
  echo "$unit critical errors=$failures";test "$failures" -eq 0
done
systemctl is-active --quiet nginx
df -B1 /opt/quantlab
echo "DEPLOYED $attempt $(date -Is)"
changed=0
trap - EXIT
