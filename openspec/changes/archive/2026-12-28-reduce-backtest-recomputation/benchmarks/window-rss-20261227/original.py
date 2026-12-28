"""Recompute threshold crossings from immutable observations, without real data."""
from pathlib import Path
import json,csv,statistics,hashlib
root=Path(__file__).resolve().parent
old=root.parent/'read-v3-20261227'
M=1048576
rows=[]
raw=[]
manifest={line.split()[1]:line.split()[0] for line in (old/'SHA256SUMS').read_text().splitlines()}
for name in ('groups1','follow2'):
    path=name+'/pairs.jsonl'
    assert hashlib.sha256((old/path).read_bytes()).hexdigest()==manifest[path]
    raw.extend((name,r) for r in map(json.loads,(old/path).open()) if (r['workload'],r['layout'],r['state'])==('research','date','cold'))
base=max(r['rss_bytes'] for name,r in raw if name=='groups1' and r['version']=='base')
limit=base*1.05
for name,r in raw:
    prep=r['stages']['preparation']/1e9
    pts=r['read_profile']['points']
    curve=[((x['ns']-pts[0]['ns'])/1e9,sum(x['rss'].values())) for x in pts]
    over=[i for i,x in enumerate(curve) if x[1]>limit]
    peak=max(curve,key=lambda x:x[1])
    v=dict(batch=name,pair=r['pair'],version=r['version'],request=r['db_tag'],prepare_s=prep,
        peak_s=peak[0],first_high_s=curve[min(over)][0] if over else None,
        last_high_s=curve[max(over)][0] if over else None,count_high=len(over),
        rss_mib=r['rss_bytes']/M,sampled_peak_mib=peak[1]/M,preparation_peak_mib=max(y/M for x,y in curve if x<=prep),
        allocated_mib=r['allocated_bytes']/M,cycles=r['gc_cycles'])
    for t in [1,2,4]:
        v[f'peak_at{t}']=max(y/M for x,y in curve if x<=prep+t)
    rows.append(v)
    if over:
        assert over==list(range(min(over),max(over)+1))
        print('threshold MiB',limit/M,v)
        print('before and after',[(round(t,3),round(b/M,3)) for t,b in curve[min(over)-2:min(over)+3]])
        with (root/'incident.csv').open('w') as f:
            print('since_start_s,since_ready_s,rss_mib',file=f)
            for t,b in curve: print(t,t-prep,b/M,sep=',',file=f)
assert len(rows)==30
for v in ('base','candidate'):
    group=[r for r in rows if r['version']==v]
    print(v,'median',*[statistics.median(r[k] for r in group) for k in ('rss_mib','peak_at1','peak_at2','peak_at4','allocated_mib','cycles')])
print('maximum RSS observation gap MiB',max(abs(r['rss_mib']-r['sampled_peak_mib']) for r in rows))
with (root/'original.csv').open('w') as f:
    writer=csv.DictWriter(f,fieldnames=rows[0].keys());writer.writeheader();writer.writerows(rows)
