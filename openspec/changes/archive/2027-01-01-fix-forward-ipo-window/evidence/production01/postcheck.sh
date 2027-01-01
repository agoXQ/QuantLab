set -euo pipefail
date -Iseconds
b=/opt/quantlab/backups/forward-ipo-e675dc23-01
sha256sum "$b"/{backtest,verified.json,receipt.json}
cat "$b/receipt.json"; echo
test ! -e /opt/quantlab/.stage-forward-ipo-e675dc23-01
test ! -e /run/forward-ipo-e675dc23-01.env
test ! -e /run/systemd/system/quantlab@backtest.service.d/zzzzzz-forward-ipo-e675dc23-01.conf
systemctl show quantlab@backtest -p NRestarts -p MainPID -p MemoryCurrent -p MemoryMax -p ActiveState
p=$(systemctl show quantlab@backtest -p MainPID --value)
sha256sum /proc/$p/exe /opt/quantlab/bin/backtest
tr '\0' '\n' </proc/$p/environ | grep '^FORWARD_\(WORKER_\)\?ENABLED='
docker inspect --format '{{.State.Status}} {{.HostConfig.NetworkMode}}' ql-restore-forward-ipo-e675dc23-01
docker exec -i -e PGOPTIONS='-c default_transaction_read_only=on -c statement_timeout=5000' quantlab-production-postgresql-1 psql -Xq -v ON_ERROR_STOP=1 -U quantlab -d quantlab_backtest <<'QEND'
select count(*) as waiting_301698 from forward_accounts where blocked like '%窗口行情 301698 %';
with recovered as (select account_id,day,recorded_at from forward_events where phase='close' and day='2026-12-31' and recorded_at>='2027-01-01 15:47:52+08' and evidence like '%finite-v1%')
select count(*) as closes,count(distinct account_id) as accounts,count(d.day) as daily,count(*) filter(where blocked is null) as clear,count(*) filter(where lease_until is null) as released, min(recorded_at) at time zone 'Asia/Shanghai' as first_at,max(recorded_at) at time zone 'Asia/Shanghai' as last_at from recovered r join forward_accounts a on a.id=r.account_id left join forward_daily d using(account_id,day);
with cohort as (select distinct account_id from forward_events where phase='close' and day='2026-12-31' and recorded_at>='2027-01-01 15:47:52+08')
select count(*) as new_fills, count(distinct (f.account_id,f.seq)) as distinct_fills, count(o.seq) as existing_orders, count(*) filter(where f.payload->>'fee' is not null) as fee_rows, count(*) filter(where o.planned_at<'2027-01-01 00:00:00+08') as prior_plans from forward_fills f join cohort c on c.account_id=f.account_id left join forward_orders o on o.account_id=f.account_id and o.seq=f.seq where f.recorded_at>='2027-01-01 15:47:52+08';
QEND
journalctl -u quantlab@backtest --since '2027-01-01 15:47:52' --no-pager -o cat | python3 -c 'import sys,json,re,collections
rows=sys.stdin.readlines()
w=[json.loads(line[line.index("{"):]) for line in rows if "{\"event\":\"forward_window_check\"" in line]
print("checks",len(w),"distinct",len(set(x["tracking"] for x in w)),"results",dict(collections.Counter(x.get("result") for x in w)),"gaps",sum(x.get("gaps",0) for x in w))
print("worker_errors",sum(bool(re.search("forward event:|forward board:|panic:|out of memory|fatal error:",line,re.I)) for line in rows))'
for uri in http://127.0.0.1:8000/healthz http://127.0.0.1/healthz http://127.0.0.1/api/v1/forward/seasons http://127.0.0.1/api/v1/dashboard/metrics;do curl -fsS --max-time 10 -o /dev/null -w '%{http_code} %{url_effective}\n' "$uri";done
df -B1 /opt/quantlab /srv/quantlab-data
