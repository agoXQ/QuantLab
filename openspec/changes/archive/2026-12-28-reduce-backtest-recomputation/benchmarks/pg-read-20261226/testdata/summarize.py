from pathlib import Path
import sys,json,statistics as st
by={}
for folder in sys.argv[1:]:
    root=Path(folder)
    vals=[json.loads(x)for x in (root/'samples.jsonl').read_text().splitlines()]
    controls=[r for r in vals if r['variant'] in ('preA','D-128')]
    out=by[folder]={}
    keys=['elapsed','cpu','system','cores','p95','rss_cgroup','anon','anon_shmem','file','shmem','temp','temp_total','read','hits','gap_ms']
    for v in dict.fromkeys(a['variant'] for a in vals):
        entries=[a for a in vals if a['variant']==v]
        assert len(entries)==3 and len({a['sha'] for a in entries})==1
        for a in entries:
            x=[list(map(int,l.split()))for l in (root/a['raw']).read_text().splitlines()]
            assert len(x)==a['samples'] and a['oom']==0
            assert (x[-1][1]-x[0][1])/1e6==a['cpu'] and (x[-1][0]-x[0][0])/1e9==a['elapsed']
            for k,i in [('anon',7),('rss_cgroup',6),('temp',11),('file',8),('shmem',9)]:
                assert max(y[i] for y in x)/2**20==a[k]
        agg=out[v]={}
        for k in keys:
            op=max if k in ('rss_cgroup','anon','anon_shmem','file','shmem','temp','gap_ms') else st.median
            agg[k]=op(x[k] for x in entries)
        for k in ('elapsed','cpu','anon'):
            ref=[x[k] for x in controls if x['variant'].startswith('pre')==v.startswith('pre')]
            base=max(ref) if k=='anon' else st.median(ref)
            agg[k+'_pct']=100*(agg[k]/base-1)
            agg[k+'_range']=[min(a[k]for a in entries),max(a[k]for a in entries)]
        print(folder,v,*(round(agg[k],2) for k in ('elapsed','cpu','cpu_pct','anon','rss_cgroup','temp','temp_total','read','hits','p95')))
Path('summary.json').write_text(json.dumps(by,indent=2)+'\n')
