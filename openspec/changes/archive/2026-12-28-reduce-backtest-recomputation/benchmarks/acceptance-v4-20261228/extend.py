"""Replicate violations in 10 more pairs and CPU fluctuations in 5, without replacing the original vote."""
import subprocess
from audit import *
import replay_history as history
from seal import save
def compare(rows):
    return read._compare({v:read.summarize([r for r in rows if r["version"]==v]) for v in bench.VERSIONS},rows[0]['workload'])
def check_follow(name,key,count,initial,origin='increment'):
    old=[r for r in rows(origin+'/pairs.jsonl') if r['workload']+'/'+r['state']==key]
    data=list(rows(name+'/pairs.jsonl'))
    plan_name='follow1' if name=='rsscheck' else name
    q=history._ReviewedPlan(js(plan_name+'.json'),candidate)
    assert ' '.join((plan_name,sha(plan_name+'.json'),history._plan_digest(q))) in Path('sealed.log').read_text().splitlines()
    assert len(data)==2*count and len(old)==10
    assert compare(old)==initial
    w,s=key.split('/')
    assert all(r['workload']==w and r['state']==s for r in data)
    bench.check_manifest(data,q,historical_increment=True)
    assert {r['db_tag']:r for r in flatten(data)}=={r['db_tag']:r for r in rows(name+'/raw.jsonl')}
    ops,procs=set(),set()
    for subset in [old,data]:
        for idx,r in enumerate(subset):
            p=idx//2+1
            assert (r['pair'],r['order'],r['version'])==(p,1+idx%2,bench.VERSIONS[(p-1+idx%2)%2])
            assert r['planned_pairs']==len(subset)//2 and bool(r.get('warmup'))==(s=='warm' and p==1)
            if r.get('warmup'):
                assert r['process']==r['warmup']['process'] and r['warmup_ns']==r['warmup']['elapsed_ns']
                assert r['elapsed_with_warmup_ns']==r['elapsed_ns']+r['warmup_ns']
            for sample in flatten([r]):
                bench.validate_sample(sample)
                bench.verify_evidence(sample,w,r['version'],{})
                assert sample['submitted']==(5 if w=='batch' else 1)==len(set(sample['operation_ids']))
                assert ops.isdisjoint(sample['operation_ids'])
                ops.update(sample['operation_ids'])
                assert all(sample[k]==v for k,v in js('fingerprints.json')[w].items())
        pool=set(r['process'] for r in subset)
        assert len(pool)==(len(subset) if s=='cold' else 2) and not pool.intersection(procs)
        procs.update(pool)
    report=dict(group=key,initial=compare(old),repeat=compare(data),pooled=compare(old+data))
    for k in ('initial','repeat','pooled'):
        v=report[k]
        print(key,k,v['violations'],v['uncertain'],v['ratios'],flush=True)
    return report
if __name__=='__main__':
    initial=js('increment/verdict.json')['groups']
    assert len(initial)==6
    actions={k:10 if g['violations'] else 5 for k,g in initial.items() if g['violations'] or g['uncertain']}
    if len(sys.argv)==1:
        save('extended-plan.json',actions)
        for i,(k,n) in enumerate(actions.items(),1):
            w,state=k.split('/')
            name='follow'+str(i)
            plan=js('increment.json')
            plan['workloads'][w]['pairs'][state]=n
            save(name+'.json',plan)
            with Path('sealed.log').open('a') as f:print(name,sha(name+'.json'),history._plan_digest(plan),file=f)
    else:assert sys.argv[1:]==['verify'] and js('extended-plan.json')==actions
    for i,(k,n) in enumerate(actions.items(),1):
        name='follow'+str(i)
        if len(sys.argv)==1:
            with open(name+'.log','x') as f:
                subprocess.run([sys.executable,'-B','-u','trial.py',name,name,k],check=True,stdout=f,stderr=subprocess.STDOUT)
        result=check_follow(name,k,n,initial[k])
        if len(sys.argv)==1:save(name+'/review.json',result)
        else:assert js(name+'/review.json')==result
    print('COMPLETE')
