"""Offline check for the two distinct ordinary/cold failures. Uses no market rows."""
from extend import *
import csv,itertools
registry=js('../../isolation.json')['repos']['QuantLab']['exports']
for n in (9,10):
    exp=js('export%d.json'%n)
    assert all(exp[k]==v for k,v in registry[n-1].items())
    assert exp['commit']==candidate
key="ordinary/cold"
for phase,metric,extra in [('increment','db_anon_shmem_peak','follow1'),('isolated','rss_bytes','rsscheck')]:
    r=js(phase+'/verdict.json')
    assert r['status']=='failed' and r['failures']==[key+': '+metric]
    cold=r['groups'][key]
    check=check_follow(extra,key,10,cold,origin=phase)
    assert js(extra+'/review.json')==check
    for v in bench.VERSIONS:
        pts=[p for p in rows(phase+'/raw.jsonl') if p['version']==v and p['workload']=='ordinary' and p['state']=='cold']
        worst=max(pts,key=lambda p:p[metric])
        assert len(pts)==5 and worst[metric]==cold[v][metric]
        if metric=='db_anon_shmem_peak':
            assert max(p['anon']+p['shmem'] for p in worst['read_profile']['points'])==worst[metric]
        else:
            assert max(sum(p['rss'].values()) for p in worst['read_profile']['points'])==worst[metric]
        print(phase,v,worst['db_tag'],metric,worst[metric])
    assert 100*cold['candidate'][metric]>105*cold['base'][metric]
    print('over budget MiB',round((cold['candidate'][metric]-1.05*cold['base'][metric])/2**20,3))
seen=set()
with open('analyze3.csv') as raw:
    for k,group in itertools.groupby(csv.DictReader(raw),lambda r:(r['db'],r['rep'])):
        data=list(group)
        assert k not in seen
        seen.add(k)
        assert data[0]['table']=='idle' and data[-1]['table']=='ready' and len({r['pid'] for r in data})==1
        top=max(data,key=lambda r:int(r['rss_anon_kib']))
        print(k,top['table'],'backend RssAnon increase MiB',(int(top['rss_anon_kib'])-int(data[0]['rss_anon_kib']))/1024)
assert len(seen)==6
print('Both original failures confirmed. No comparison is replaced.')
