date -Iseconds
uname -m
systemctl show quantlab@backtest -p MemoryMax -p MemoryHigh -p MemoryCurrent -p ActiveState -p NRestarts -p MainPID -p ActiveEnterTimestamp -p ExecMainStartTimestamp
p=$(systemctl show quantlab@backtest -p MainPID --value)
sha256sum /proc/$p/exe /opt/quantlab/bin/backtest
stat -c '%a %U:%G %s %n' /opt/quantlab/bin/backtest
ss -ltnp | grep "pid=$p," |cut -c1-110
df -B1 /opt/quantlab /srv/quantlab-data
lslocks -no PATH |grep -E 'quantlab.*(install|release)' || true
find /opt/quantlab/backups -maxdepth 4 -type f -name backtest -printf '%T+ %p\n' |sort -r |head -6
for uri in http://127.0.0.1:8000/healthz http://127.0.0.1/healthz http://127.0.0.1/api/v1/forward/seasons;do curl -fsS --max-time 8 -o /dev/null -w '%{http_code} %{url_effective}\n' "$uri";done
docker exec -i -e PGOPTIONS="-c default_transaction_read_only=on -c lock_timeout=1500 -c statement_timeout=5000" quantlab-production-postgresql-1 psql -Xq -v ON_ERROR_STOP=1 -U quantlab -d quantlab_backtest <<'PG'
select pg_size_pretty(pg_database_size(current_database())) as db_size,(select count(*) from backtest_job where status in ('RUNNING','QUEUED','CREATED')) as jobs,(select count(*) from backtest_dispatch where due is not null or lease_until>now()) as dispatch,(select count(*) from forward_accounts where lease_until>now()) as leases,(select count(*) from forward_accounts where blocked like '%窗口行情 301698 %' and lease_until>now()) as wait_leases;
begin read only;
set local statement_timeout='5s';
with waits as (
 select a.phase, a.revision,a.due, a.checkpoint, a.blocked, convert_from(b.payload,'UTF8')::jsonb as snap
 from forward_accounts a join forward_snapshots b on b.account_id=a.id
 where a.blocked like '%窗口行情 301698 %'
), flags as (
 select (snap#>>'{Config,lookback_bars}')::int as width,snap ? 'Plan' as planned,phase,due,revision,
 exists(select 1 from (values ('301698'),('920316'),('688766')) c(code)
 where (checkpoint #> '{Port,Positions}') ? c.code
 or exists (select from jsonb_array_elements(coalesce(nullif(checkpoint->'Pending','null'::jsonb),'[]'::jsonb)) p where p->>'stock_code'=c.code)
 or exists (select from jsonb_array_elements_text(coalesce(nullif(snap#>'{Plan,References}','null'::jsonb),'[]'::jsonb)) r where r like 'equity:'||c.code||'.%')) as protected
 from waits
)
select width,planned,count(*) as waiting,count(*) filter(where phase='close' and due<=now()) as due_close,
 count(*) filter(where revision>0) as history_count,count(*) filter(where protected) as overlaps
from flags group by width,planned order by 1,2;
rollback;
PG
