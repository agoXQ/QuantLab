"""Seal independent expectations and exact worker identities before the first timed pair."""
import hashlib,json,os,sys
from pathlib import Path
from replay_history import _plan_digest
def sha(p):return hashlib.sha256(Path(p).read_bytes()).hexdigest()
def js(p):return json.loads(Path(p).read_text())
def save(p,d):
    with Path(p).open('x') as f:json.dump(d,f,sort_keys=True,indent=2,ensure_ascii=False)
base='62e483567c827f692e1efad228fa04eff9852fad'
increment='0e16491f55694ee0b64c53e0c6fc9b7fefcc60b9'
candidate='3172430f9b3f262324af8fe918dd8daffcce5bc0'
versions={'start':base,'previous':increment,'current':candidate}
history=Path(os.environ['H'])
tmp=Path(os.environ['X'])
source=tmp/'input'
test=Path(os.environ['T'])
def prepare():
    assert sha('v2/plan.json')=='b7f8d53098f6b316be77fc20edc5b8168155cc77eefddae461896c58fccc2e52'
    assert sha(source/'universe')==js("universe.json")["pool_digest"]
    for p in ['input.json','universe.json']:assert sha(p)==sha(history/p)
    assert sha('dual.json')==sha(history/'testdata/supplement/dual.json')
    partition=js('partitions.json')
    data=dict(validation='same local files verified against 2026-12-26 summaries, isolated 2026-12-28 generation 2 / 3172430 approval',
              sources=js(history/'testdata/supplement/source-summary.json'),
              archive=js('input.json'),pool=js('universe.json'),support=js('dual.json'),
              split=sha('partitions.json'),proof=sha(history/'testdata/supplement/proof.sha256'))
    save('data.json',data)
    exports={'test':js('export11.json'),'build':js('export12.json')}
    assert exports['test']['commit']==candidate and exports['test']['digest']==exports['build']['digest']
    ref={}
    fields=('actual_input_digest','output_digest','ordered_signal_digest','ordered_trace_digest','resource_digest')
    for line in (history/'hist01/raw.jsonl').open():
        s=json.loads(line)
        values={k:s[k] for k in fields}
        assert ref.setdefault(s['workload'],values)==values
    save('fingerprints.json',ref)
    obs=dict(cpu='PG16.16 4 cores 4 GiB shared_buffers=512MiB work_mem=32MiB',
             app='6P GOGC 100 GOMEMLIMIT 2600MiB single service worker',
             cache='PG natural, cold=new application, warm=per binary same application and result DB',
             trace='streaming business digests, no forced GC, no heap probes, no per-stock clocks',
             sample='replay_profile Monitor at 80ms, PG+single process from PRESS begin to readable',
             files={k:sha(k) for k in ('seal.py','trial.py','instrument.py','workers.sh','population.py')},
             tools={k:sha(test/'scripts'/k) for k in ('replay_bench.py','replay_history.py','replay_read_bench.py','replay_profile.py')},
             fixture={k:sha(history/'testdata'/k) for k in ('compile.py','original.go.txt','trace/trace_observer.go','trace/trace_fixture_test.go','trace/prepare.py')})
    save('observer.json',obs)
    workers={}
    for worker,root in [('start',tmp/'observed-base'),('previous',tmp/'increment'),('current',test)]:
        p=tmp/worker
        meta=dict(commit=versions[worker],binary=sha(p/'worker.test'),complete_overlay=js(p/'trace.sources.json'),
                  locks={k:sha(root/k) for k in ['go.mod','go.sum','go.work','go.work.sum']},
                  settings=sha('observer.json'),fixture=sha(p/'fixture.go'),
                  original_patch=sha(history.parent/'baseline-observers.diff') if worker=='start' else None)
        save(worker+'.json',meta)
        workers[worker]=dict(binary_sha256=meta['binary'],artifact_manifest_digest=sha(worker+'.json'))
    for mode,control in [('formal','start'),('increment','previous')]:
        q=dict(profile='acceptance' if mode=='formal' else 'diagnostic',protocol='read-history-v4',base=versions[control],
               candidate=candidate,history_manifest_digest=sha('data.json'),exports=exports,workloads={})
        for w in ['ordinary','research','batch']:
            old=js(history/'plan.json')['workloads'][w]
            digest=sha(history/(w+'-request.json'))
            assert old['input_digest']==digest
            assert old['resource_digest']==ref[w]['resource_digest']
            identity=dict(input_digest=digest,input_kind='historical',workload_size=5166,
                actual_input_digest=ref[w]['actual_input_digest'],resource_digest=old['resource_digest'],
                initial_state_digest={s:_plan_digest(dict(state=s,work=w,config=obs,history=sha('data.json'))) for s in ('cold','warm')},
                pairs=dict(cold=5,warm=5),observer_digest=sha('observer.json'),base=workers[control],candidate=workers['current'])
            if w=='ordinary': identity['daily']=partition['daily']
            else:identity.update(pool=partition['pool'],path='packed')
            q['workloads'][w]=identity
        if mode=='formal':
            sub=js('v2/plan.json')
            assert sub['base']==base and sub['candidate']==candidate
            q['workloads']['v2']=sub['workloads']['v2']
        save(mode+'.json',q)
        print(mode,sha(mode+'.json'),_plan_digest(q),flush=True)
if __name__=='__main__':prepare()
