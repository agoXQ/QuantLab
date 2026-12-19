"""Read one consistent aggregate snapshot. No identifiers leave PostgreSQL."""
import csv
import json
import os
import re
from pathlib import Path
import time

from observability_snapshot import OUT, query, read

SQL = """
BEGIN ISOLATION LEVEL REPEATABLE READ READ ONLY;
SET LOCAL statement_timeout='9s';
WITH pending AS (
 SELECT CASE WHEN cardinality(universe)>=1000 THEN 'wide' ELSE 'fixed' END pool,
 status, floor(extract(epoch FROM now()-created_at))::int age
 FROM backtest_job WHERE status IN ('CREATED','QUEUED','RUNNING')
), queues AS (
 SELECT pool,count(*) FILTER (WHERE status!='RUNNING') n,
 greatest(0,max(age) FILTER (WHERE status!='RUNNING')) oldest,
 count(*) FILTER (WHERE status!='RUNNING' AND age>300) delayed,
 count(*) FILTER (WHERE status='RUNNING') running FROM pending GROUP BY pool
), events AS (
 SELECT floor(extract(epoch FROM finished)*1000)::bigint ms,pool_type,status,count(*) n
 FROM backtest_outcome WHERE finished >= now()-interval '14 days' GROUP BY 1,2,3
), failures AS (
 SELECT pool_type,stage,code,count(*) n FROM backtest_outcome WHERE status='FAILED' GROUP BY 1,2,3
), durations AS (
 SELECT pool_type,key,ceil(value::numeric*10)/10 seconds,count(*) n
 FROM backtest_outcome CROSS JOIN LATERAL jsonb_each_text(durations) GROUP BY 1,2,3
), totals AS (
 SELECT pool_type,status,count(*) n FROM backtest_outcome GROUP BY 1,2
)
SELECT json_build_array(
 (SELECT json_agg(json_build_array(instance,configured,active)) FROM backtest_worker_health WHERE seen>now()-interval '45 seconds'),
 (SELECT json_agg(json_build_array(pool,n,oldest,delayed,running)) FROM queues),
 (SELECT json_agg(json_build_array(ms,pool_type,status,n)) FROM events),
 (SELECT json_agg(json_build_array(pool_type,stage,code,n)) FROM failures),
 (SELECT json_agg(json_build_array(pool_type,key,seconds,n)) FROM durations),
 floor(extract(epoch FROM now()))::bigint,
 count(*) FILTER (WHERE state='active'),
 count(*) FILTER (WHERE state='active' AND wait_event_type IS NOT NULL),
 (SELECT json_agg(json_build_array(pool_type,status,n)) FROM totals)
) FROM pg_stat_activity WHERE datname=current_database() AND pid<>pg_backend_pid();
COMMIT;
"""


def render(workers, queues, events, failures, durations, stamp, active, waiting, totals=None):
    lines = []
    def emit(name, value, **labels):
        suffix = ','.join(k+'='+json.dumps(str(v)) for k,v in labels.items())
        if suffix:
            suffix = '{'+suffix+'}'
        lines.append(f'quantlab_backtest_{name}{suffix} {int(value)}')

    emit('last_success_seconds', stamp)
    emit('db_active', active)
    emit('db_waiting', waiting)
    for instance, slots, used in workers or []:
        if not re.fullmatch(r'[a-z][a-z0-9_-]{0,31}',instance):
            continue
        emit('workers_configured', slots, worker_instance=instance)
        emit('workers_active', used, worker_instance=instance)
    counts = {(p,s): n for p,s,n in totals or []}
    by_pool = {p: values for p,*values in queues or []}
    for pool in ('fixed','wide'):
        for key,n in zip(('queued','oldest_wait_seconds','delayed','running'),by_pool.get(pool,[0]*4)):
            emit(key,n,pool_type=pool)
        for status in ('COMPLETED','FAILED','CANCELLED'):
            emit('finished_total',counts.get((pool,status),0),pool_type=pool,status=status)
    for pool,stage,code,n in failures or []:
        emit('failures_total',n,pool_type=pool,stage=stage,code=code)
    bounds = [0.1,0.5,1,2,5,10,30,60,120,300,600,1200,3600,7200,'+Inf']
    for pool in ('wide','fixed'):
        for stage in ('queue','execution','LOADING_DATA','COMPUTING','MATCHING','PRE_RUN_VERIFICATION','POST_RUN_VERIFICATION','PERSISTING'):
            samples = [(t,n) for p,s,t,n in durations or [] if p==pool and s==stage]
            for le in bounds:
                count = sum(n for t,n in samples if t<=float(le))
                emit('duration_seconds_bucket',count,pool_type=pool,stage=stage,le=le)
    return '\n'.join(lines)+'\n'


def publish(path, data):
    temp = path.with_suffix('.tmp')
    temp.write_text(data)
    temp.chmod(0o644)
    os.replace(temp,path)


if __name__ == '__main__':
    csv.field_size_limit(32*1024*1024)
    rows = csv.reader(query('quantlab_backtest',SQL).splitlines())
    next(rows)
    data = json.loads(next(rows)[0])
    output = render(*data)
    pid = read(['/usr/bin/systemctl','show','quantlab@backtest.service','--property=MainPID','--value']).strip()
    if pid.isdecimal() and pid!='0':
        try:
            for line in Path('/proc',pid,'status').read_text().splitlines():
                if line.startswith('VmRSS:'):
                    output += f'quantlab_backtest_rss_bytes {int(line.split()[1])*1024}\n'
        except FileNotFoundError:
            pass
    directory = OUT.parent/'backtests'
    directory.mkdir(exist_ok=True,mode=0o755)
    publish(directory/'events.json',json.dumps([data[5],data[2] or []]))
    publish(OUT.with_name('quantlab-backtests.prom'),output)
