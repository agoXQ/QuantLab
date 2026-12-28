"""Recheck the independent six-group control against the same reviewed plan."""
from audit import *
from extend import compare
from collections import Counter
repeated=list(rows("isolated/pairs.jsonl"))
r=history.report_v4(repeated,js("increment.json"),formal=False,candidate=candidate)
assert r==js("isolated/verdict.json") and len(r['groups'])==6
assert {x['db_tag']:x for x in flatten(repeated)}=={x['db_tag']:x for x in rows('isolated/raw.jsonl')}
print('control',r['status'],r['failures'],r['uncertain'])
for k,g in r['groups'].items():
    print(k,g["violations"],g["uncertain"])
    assert g==compare([p for p in repeated if p['workload']+'/'+p['state']==k])
print('inputs and outputs')
operations=set()
seen=set()
fp=js('fingerprints.json')
for phase in ('formal','increment','follow1','isolated',*sys.argv[1:]):
    records=list(rows(phase+'/raw.jsonl'))
    for p in records:
        assert all(p[k]==v for k,v in fp[p['workload']].items())
        assert not operations.intersection(p['operation_ids'])
        operations.update(p['operation_ids'])
        assert not p['oom'] and p['sampling_complete'] and not p['db_swap_peak']
    processes=set(p['process'] for p in records)
    assert not processes.intersection(seen)
    seen.update(processes)
    print(phase,len(records),sum(p['reports'] for p in records),sum(p['db_samples'] for p in records),round(max(p['db_gap_s'] for p in records),5),max(abs(p['db_meter_vs_app']-1) for p in records),Counter(p['effective_count'] for p in records))
print('unique operations',len(operations))
cold=[]
for phase in ('increment','follow1','isolated',*sys.argv[1:]):
    for p in rows(phase+'/raw.jsonl'):
        if p['workload']!='ordinary' or p['state']!='cold':continue
        pts=p['read_profile']['points']
        db=max(pts,key=lambda i:i['anon']+i['shmem'])
        app=max(pts,key=lambda i:sum(i['rss'].values()))
        cold.append(dict(trial=phase,tag=p["db_tag"],arm=p['version'],elapsed_s=p['elapsed_ns']/1e9,
            rss=p["rss_bytes"],sampled_rss=p['app_sampled_rss_bytes'],rss_at_s=(app['ns']-pts[0]['ns'])/1e9,
            allocated=p['allocated_bytes'],gc_cycles=p['gc_cycles'],pg_anon=db["anon"],pg_shmem=db["shmem"],
            pg_peak_at_s=(db['ns']-pts[0]['ns'])/1e9,pg_cpu_s=p["db_cpu_ns"]/1e9,pg_temp=p['temp_written_bytes']))
with open('ordinary-cold.csv','w',newline='') as f:
    writer=csv.DictWriter(f,fieldnames=cold[0])
    writer.writeheader()
    writer.writerows(cold)
print('all observations reproduced')
