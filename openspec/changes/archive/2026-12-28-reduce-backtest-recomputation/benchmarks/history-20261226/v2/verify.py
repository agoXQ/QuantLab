"""Verify V2 files separately from the full four-workload decision."""
from pathlib import Path
import json,sys,hashlib,statistics
d=Path(__file__).resolve().parent
sys.path.insert(0,str(Path(sys.argv[1]).resolve()/'scripts'))
import replay_bench as rules
def digest(path):return hashlib.sha256(path.read_bytes()).hexdigest()
assert digest(d/'plan.json')=='2c1300e411eda6a41e1f35e7fe8d28850ce41fd5714155be44aa93b415b6064c'
plan=json.loads((d/'plan.json').read_text())
cfg=plan['workloads']['v2']
for ver in ['base','candidate']:
    assert digest(d/(ver+'-artifact.json'))==cfg[ver]['artifact_manifest_digest']
    if (d/(ver+'.test')).exists():assert digest(d/(ver+'.test'))==cfg[ver]['binary_sha256']
for state in ['cold','warm']:
    assert digest(d/(state+'-state.json'))==cfg['initial_state_digest'][state]
assert digest(d/'observer.json')==cfg['observer_digest']
obs=json.loads((d/'observer.json').read_text())
assert digest(d/'run.py')==obs['controller']
for name,sha in obs['source'].items():
    if (d/'overlay'/name).exists():assert digest(d/'overlay'/name)==sha
raw=[json.loads(s) for s in (d/'raw.jsonl').read_text().splitlines()]
rows=[json.loads(s) for s in (d/'pairs.jsonl').read_text().splitlines()]
assert len(raw)==22 and len(rows)==20
rules.check_manifest(rows,plan)
groups=rules.pairs(rows,['v2'])
charged={}
for r in rows:
    for row in (r,r.get('warmup')):
        if row:charged[row['operation_ids'][0]]=row
assert len(charged)==22
for r in raw:
    a=r['row']
    assert a['process']==str(r['worker'])
    b=charged[a['operation_ids'][0]]
    assert all(b[k]==v for k,v in a.items())
    assert all(b[k]==v for k,v in r['request'].items())
    assert a['peak_by_service']=={'engine':a['rss_bytes']}
    assert r['received_monotonic_ns']-r['started_monotonic_ns']>=a['elapsed_ns']
    assert a['trades']==87 and a['explanations']==a['portfolios']==120
    assert a['output_digest']=='86ec90fae4d1e26b7bb1384e8eaa09200b47160522d8a08906ff8d17962cc375'
for k in ('input_digest','output_digest','ordered_signal_digest','ordered_trace_digest','signal_count','evaluations','portfolios','orders','trades'):
    values={r['row'][k] for r in raw}
    assert len(values)==1
    print(k,*values)
summ=json.loads((d/'summary.json').read_text())
for (_,state),group in groups.items():
    ms=[]
    peaks=[]
    for v in ('base','candidate'):
        part=[r for r in group if r['version']==v]
        allruns=[row for p in part for row in [p,p.get('warmup')] if row]
        assert rules.summarize(part)==summ[state][v]
        assert len({r['process'] for r in allruns})==(5 if state=='cold' else 1)
        ms.append(statistics.median(r['elapsed_ns']+r['warmup_ns'] for r in part)/1e6)
        peaks.append(max(r['rss_bytes'] for r in allruns)/2**20)
        print(state,v,'median_ms=%.2f'%ms[-1], 'max_MiB=%.2f'%peaks[-1],
              'alloc_GiB=%.3f'%(statistics.median(r['allocated_bytes'] for r in part)/2**30),
              'signal_observer_median_ms=%.3f'%(statistics.median(r['observer_ns'] for r in allruns)/1e6),
              'post_run_digest_ms=%.3f'%(statistics.median(r['post_run_digest_ns'] for r in allruns)/1e6),
              'warmup_ms=%.2f'%(part[0]['warmup_ns']/1e6))
    rt,rr=ms[1]/ms[0],peaks[1]/peaks[0]
    print(state,'elapsed=%.3f%%'%(100*rt),'peak=%.3f%%'%(100*rr))
    assert rr<=1.05 and rt<=(.70 if state=='cold' else 1.05)
print("V2-only pair and threshold checks passed. No decision for the remaining workloads.")

