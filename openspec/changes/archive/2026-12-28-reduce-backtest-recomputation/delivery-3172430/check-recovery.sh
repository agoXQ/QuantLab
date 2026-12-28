date -Is
running backtest "$bt" "$old_bt"
running mcp "$mcp" "$old_mcp"
hash_check "$route" "$old_route"
nginx -t
public_check
rpc_probe Preflight
idle_check
for unit in "$bt" "$mcp";do
  journalctl --since '@1798447824' -u "$unit" --no-pager -o cat | awk -v u="$unit" 'BEGIN{n=0; bad=0} {n++} /panic:|fatal error:|failed to (connect|migrate)|migration failed|Failed with result|out of memory|Failed to start/{bad++} END{print u,"journal lines",n,"critical",bad; if(n==0||bad>0) exit 1}'
done
db_read quantlab_backtest "SELECT column_default,is_nullable,data_type FROM information_schema.columns WHERE table_name='backtest_preflight' AND column_name='delivery';SELECT indexdef FROM pg_indexes WHERE indexname IN ('backtest_preflight_unclaimed','backtest_receipt_created_job');SELECT count(*) FROM backtest_preflight WHERE delivery<>0"
(cd /opt/quantlab/backups/bt-3172430-20261228-01 && sha256sum -c original.sha)
for unit in "$bt" "$mcp";do systemctl show "$unit" -p MemoryCurrent -p ActiveState -p NRestarts;done
date -Is
