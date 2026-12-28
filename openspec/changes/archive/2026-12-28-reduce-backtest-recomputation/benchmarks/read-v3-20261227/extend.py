"""Repeat all groups with a violation or unstable direction, keeping the initial verdict unchanged."""
import json
import os
import subprocess
import sys
from pathlib import Path
from audit import root,plan,records,reader,observation,save,replay_bench

def compare(rows):
    return reader._compare({v:reader.summarize([s for s in rows if s['version']==v])
                            for v in ('base','candidate')},rows[0]['workload'])

def main():
    v=json.loads((root/'groups1/verdict.json').read_text())
    assert len(v['groups'])==12
    cases={key:10 if g['violations'] else 5 for key,g in v['groups'].items()
           if g['violations'] or g['uncertain']}
    out=root/'extra'
    out.mkdir()
    (out/'design.json').write_text(json.dumps(cases,indent=2))
    for i,(key,n) in enumerate(cases.items()):
        l,w,s=key.split('/')
        name=f'follow{i+1}'
        with (out/(name+'.log')).open('x') as log:
            subprocess.run([sys.executable,'-B','-u','run.py',name,key],cwd=root,
                env=dict(os.environ,READ_PAIRS=str(n)),check=True,stdout=log,stderr=subprocess.STDOUT)
        rows=list(records(name+'/pairs.jsonl'))
        assert len(rows)==n*2
        old=[r for r in records('groups1/pairs.jsonl') if (r['layout'],r['workload'],r['state'])==(l,w,s)]
        assert compare(old)==v['groups'][key]
        ref,ops,procs={},set(),set()
        for part in (old,rows):
            for ix,r in enumerate(part):
                p=1+ix//2
                assert r['planned_pairs']==len(part)//2 and r['pair']==p and r['order']==1+ix%2
                assert (r['layout'],r['workload'],r['state'])==(l,w,s)
                assert r['version']==('base','candidate')[(p-1+ix%2)%2]
                assert bool(r.get('warmup'))==(p==1 and s=='warm')
                if 'warmup' in r:
                    assert r['process']==r['warmup']['process'] and r['warmup_ns']==r['warmup']['elapsed_ns']
                for x in [r]+([r['warmup']] if 'warmup' in r else []):
                    replay_bench.validate_sample(x)
                    reader._evidence(x,plan['workloads'][w],plan,ref)
                    assert x['binary_sha256']==plan['files'][x['version']]
                    assert x['observer_digest']==plan['inputs']['run.py']
                    assert ops.isdisjoint(x['operation_ids']) and len(set(x['operation_ids']))==x['submitted']
                    ops.update(x['operation_ids'])
            processes=set(r['process'] for r in part)
            assert len(processes)==(len(part) if s=='cold' else 2) and procs.isdisjoint(processes)
            procs.update(processes)
        save(name+'/rounds.csv',[observation(x) for x in records(name+'/raw.jsonl')])
        result=dict(group=key,initial=compare(old),repeat=compare(rows),pooled=compare(old+rows))
        (out/(name+'.json')).write_text(json.dumps(result,indent=2))
        for phase in ('initial','repeat','pooled'):
            a=result[phase]
            print(key,phase,a['ratios'],a['violations'],a['warnings'],flush=True)

if __name__=='__main__':
    main()

