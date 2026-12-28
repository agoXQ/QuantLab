"""Recompute resource aggregates from immutable worker JSONL and PG cgroup counters.
Run in the evidence directory. Never read a database or market data file.
"""
import csv, json, sys, statistics, math, hashlib
from pathlib import Path
from collections import defaultdict

def read(name):
    return [json.loads(x) for x in Path(name).read_text().splitlines()]
def check(truth, reason):
    if not truth:
        raise ValueError(reason)
def digest(p):
    return hashlib.sha256(Path(p).read_bytes()).hexdigest()
def p95(data):
    return sorted(data)[math.ceil(.95*len(data))-1]
def mib(n):
    return n/(2**20)
def counters(r):
    name=r['db_tag']
    data=[list(map(int,x.split())) for x in Path('hist01',name+'.tsv').read_text().splitlines()]
    check(len(data)==r['db_samples'] and all(len(a)==12 for a in data), name+' rows')
    dif=lambda i:data[-1][i]-data[0][i]
    span=dif(0)/1e9
    peak=lambda i:max(t[i] for t in data)
    check(all(b[0]>a[0] and b[1]>=a[1] for a,b in zip(data,data[1:])), name+' counter order')
    cpu=[(b[1]-a[1])*1000/(b[0]-a[0]) for a,b in zip(data,data[1:]) if b[0]-a[0]>100000000]
    gap=max(b[0]-a[0] for a,b in zip(data,data[1:]))/1e9
    for k,v in dict(db_elapsed_ns=dif(0),db_cpu_ns=dif(1)*1000,db_user_ns=dif(2)*1000,
                    db_system_ns=dif(3)*1000,db_throttle_count=dif(4),db_throttle_ns=dif(5)*1000,
                    db_peak_bytes=peak(6),db_anon_peak=peak(7),db_file_peak=peak(8),db_shmem_peak=peak(9),
                    oom=bool(dif(10)),temp_peak_bytes=peak(11),db_gap_s=gap,db_mean_cores=dif(1)/1e6/span,
                    db_meter_vs_app=dif(0)/r['elapsed_ns'],db_p95_cores=p95(cpu),db_high_cores=max(cpu)).items():
        check(r[k]==v,name+' invalid '+k)
    # CPU at the nearest observation to preflight ready. Raw CPU for each whole run is exact.
    idx=min(range(len(data)),key=lambda i:abs(data[i][0]-data[0][0]-r['stages']['preparation']))
    before,after=([int(x) for x in r['sql_'+k].split('|')[1:]] for k in ('before','after'))
    ret=dict(workload=r['workload'],state=r['state'],version=r['version'],pair=r['pair'],order=r['order'],
             elapsed=r['elapsed_ns']/1e9,rss=mib(r['rss_bytes']),allocated_gib=r['allocated_bytes']/2**30,
             prep=r['stages']['preparation']/1e9,cpu=dif(1)/1e6,cpu_user=dif(2)/1e6,cpu_system=dif(3)/1e6,
             cpu_prep=(data[idx][1]-data[0][1])/1e6,db_s=span,cores=dif(1)/1e6/span,
             p95_cores=p95(cpu),high_cores=max(cpu),db_peak=mib(peak(6)),db_anon=mib(peak(7)),
             anon_shmem=mib(max(a[7]+a[9] for a in data)),db_file=mib(peak(8)),shmem=mib(peak(9)),
             db_tmp=mib(peak(11)),spool=mib(r['host_temp_spool_bytes']),throttle_n=dif(4),
             throttle_s=dif(5)/1e6,db_samples=len(data),max_gap_ms=gap*1e3,interval_error_pct=100*abs(r['db_meter_vs_app']-1),
             quotes_temp_mib=mib(after[1]-before[1]),quotes_block_reads=after[2]-before[2],
             output_delta=mib(r['storage']['after']-r['storage']['before']),raw_after=r['db_storage']['after']['raw'],
             observer_s=r['observer_ns']/1e9,observer_post_s=r['observer_post_ns']/1e9,
             reports=r['reports'],tag=name)
    return ret,cpu

def analyze(rs):
    for version,folder in [('base','a1'),('candidate','b1')]:
        manifest=json.loads(Path(version+'-artifact.json').read_text())
        source=Path('testdata',folder,'replay_service_bench_test.go.txt')
        if not source.exists():source=Path(folder,'replay_service_bench_test.go')
        check(digest(source)==manifest['overlay']['sha256']['app/backtest/tests/replay_service_bench_test.go'],version+' fixture digest')
        for fragment in ['market.NewMarketBarRepository(quotes), "none")','MarketData: data, MarketVersions: src','Adjustment: "none"']:
            check(fragment in source.read_text(),version+' adjustment setting')
    groups=defaultdict(list)
    refs={}
    details=[]
    for r in rs:
        k=(r['workload'],r['state'],r['version'])
        # Ordinary CreateBacktest stores neither research-only field. Check the actual adapter above.
        ordinary=k[0]=='ordinary'
        check(r['actual_version']=='tdx-none-64e4a632' and r['adjustment']==('' if ordinary else 'none'),r['db_tag']+' adjustment')
        check(r['warmup_start']==('' if ordinary else '2020-10-09'),r['db_tag']+' warmup')
        if k[2]=='candidate':
            c=r['counters']
            check(c['ordinary_rows']==5664134 if ordinary else c['source_rows']==5886929 and c['source_scans']==1,r['db_tag']+' rows')
        check(r['effective_count']==r['workload_size']==5166 and not r.get('excluded_count') and not r.get('missing_count'),r['db_tag']+' coverage')
        hashes={field:r[field] for field in ('actual_input_digest','input_digest','ordered_signal_digest','ordered_trace_digest','output_digest')}
        check(refs.setdefault(k[0],hashes)==hashes,r['db_tag']+' content')
        check(r['shared_process'] and all(x==r['rss_bytes'] for x in r['peak_by_service'].values()),r['db_tag']+' rss')
        rec,vals=counters(r)
        details.append(rec)
        groups[k].append((rec,vals))
    out={}
    for (w,s,v),g in groups.items():
        mat=[rec for rec,_ in g]
        cpu=[n for _,c in g for n in c]
        measured=[m for m in mat if m['pair']]
        if not measured:continue
        warm=next((m for m in mat if not m['pair']),{})
        med=lambda k:statistics.median(m[k] for m in measured)
        incl=lambda k:statistics.median(m[k]+(warm.get(k,0) if m['pair']==1 else 0) for m in measured)
        peak=lambda k:max(m[k] for m in mat)
        tot=lambda k:sum(m[k] for m in mat)
        a=dict(count=len(measured),reports=tot('reports'),elapsed=incl('elapsed'),elapsed_net=med('elapsed'),
               max_net=peak('elapsed'),prep=med('prep'),rss=peak('rss'),allocated_gib=med('allocated_gib'),
               cpu=incl('cpu'),cpu_net=med('cpu'),cpu_total=tot('cpu'),cpu_user=tot('cpu_user'),
               cpu_system=tot('cpu_system'),cpu_prep=med('cpu_prep'),elapsed_total=tot('elapsed'),
               db_s=tot('db_s'),cores=tot('cpu')/tot('db_s'),p95_cores=p95(cpu),high_cores=max(cpu),
               db_peak=peak('db_peak'),db_anon=peak('db_anon'),anon_shmem=peak('anon_shmem'),
               db_file=peak('db_file'),shmem=peak('shmem'),db_tmp=peak('db_tmp'),spool=peak('spool'),
               throttle_n=tot('throttle_n'),throttle_s=tot('throttle_s'),db_samples=tot('db_samples'),
               max_gap_ms=peak('max_gap_ms'),interval_error_pct=peak('interval_error_pct'),
               quotes_temp_mib=tot('quotes_temp_mib'),quotes_block_reads=tot('quotes_block_reads'),
               output_delta=med('output_delta'),raw_after=peak('raw_after'),observer_s=tot('observer_s'),
               observer_post_s=tot('observer_post_s'))
        out.setdefault(w+'/'+s,{})[v]=a
    return dict(groups=out,digests=refs),details
def check_set(rs):
    bound={r['db_tag']:r for r in rs}
    seen=set()
    for p in read('hist01/pairs.jsonl'):
        warm=p.pop('warmup',None)
        if warm:
            check(p.pop('warmup_ns')==warm['elapsed_ns'],'preload timing')
            check(p.pop('elapsed_with_warmup_ns')==warm['elapsed_ns']+p['elapsed_ns'],'total timing')
        for x in (p,warm):
            if not x: continue
            k=x['db_tag']
            check(k not in seen and bound[k]==x,k+' altered or duplicate')
            seen.add(k)
    check(len(seen)==len(rs)==66,'missing or extra samples')
    check(digest('plan.json')=='9f9d97ed5e1076d68b02f7cf6f1a67d202e48d16bfa7d9fe99e4ae5d54a1a439','plan changed')
    plan=json.loads(Path('plan.json').read_text())
    for w in ('batch','research','ordinary'):
        p=plan['workloads'][w]
        check(p['input_digest']==digest(w+'-request.json'),'input changed')
        for v in ('base','candidate'):
            check(p[v]['artifact_manifest_digest']==digest(v+'-artifact.json'),'artifact changed')
    if Path('verdict.json').exists():
        verdict=json.loads(Path('verdict.json').read_text())
        for k,both in out['groups'].items():
            if not verdict['groups']:break
            for v,g in both.items():
                d=verdict['groups'][k][v]
                check(abs(d['db_cpu_ns']/1e9-g['cpu_total'])<1e-6 and d['rss_bytes']/2**20==g['rss'] and d['elapsed_ns']/1e9==g['elapsed'],k+' verdict inconsistent')
if __name__=='__main__':
    rows=read('hist01/raw.jsonl')
    out,details=analyze(rows)
    if '--partial' not in sys.argv:
        check_set(rows)
        Path('resources.json').write_text(json.dumps(out,indent=2,sort_keys=True)+'\n')
        with open('rounds.csv','w',newline='') as f:
            w=csv.DictWriter(f,fieldnames=details[0].keys(),lineterminator='\n')
            w.writeheader()
            w.writerows(details)
    print('samples',len(rows),'PG readings',sum(r['db_samples'] for r in rows),'reports',sum(r['reports'] for r in rows))
    for k,z in out['groups'].items():
        for v,d in z.items():
            print(k,v,d['count'],*(f'{name}={d[name]:.3f}' for name in ['elapsed','rss','cpu','cpu_total','cores','p95_cores','db_peak','anon_shmem','cpu_prep','db_tmp','max_gap_ms']))
