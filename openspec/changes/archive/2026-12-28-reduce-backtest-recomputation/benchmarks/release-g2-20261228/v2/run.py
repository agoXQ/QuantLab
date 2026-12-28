"""Execute V2 dual-native with two warm workers and ten cold workers."""
import contextlib,hashlib,json,os,select,subprocess,sys,time
from pathlib import Path
d=Path(__file__).resolve().parent
sys.path.insert(0,str(Path(sys.argv[1]).resolve()/'scripts'))
import replay_bench as rules
def digest(p):return hashlib.sha256(p.read_bytes()).hexdigest()
plan=json.loads((d/'plan.json').read_text())
cfg=plan['workloads']['v2']
tmp=Path(os.environ["TMP_BASE"])
candidate=plan["exports"]["test"]
assert plan["protocol"]=="read-history-v4" and candidate["commit"]==plan["candidate"]
assert str(Path(sys.argv[1]).resolve())==candidate["path"]
phase=sys.argv[3]
assert phase in ("calibrate","pairs")
out=d/phase
out.mkdir()
assert digest(d/'plan.json')==sys.argv[2]
assert digest(d/'observer.json')==cfg['observer_digest']
assert digest(d/'run.py')==json.loads((d/'observer.json').read_text())['controller']
versions=['base','candidate']
e=dict(os.environ,**json.loads((d/'resources.json').read_text())['env'])
for v in versions:
    assert digest(tmp/(v+'.test'))==cfg[v]['binary_sha256']
    assert digest(d/(v+'-artifact.json'))==cfg[v]['artifact_manifest_digest']
@contextlib.contextmanager
def proc(v):
    p=subprocess.Popen([str(tmp/(v+'.test')),'-test.run=^TestReplayMAWorker$','-test.timeout=15m'],cwd=d,env=e,stdin=subprocess.PIPE,stdout=subprocess.PIPE,stderr=subprocess.STDOUT,text=True,bufsize=1)
    try:
        yield p
        p.stdin.close()
        status=p.wait(timeout=20)
        extra=p.stdout.read()
        print(f"worker={p.pid} exit={status} {extra.strip()}",flush=True)
        assert status==0 and extra.strip()=='PASS'
    finally:
        if p.poll() is None:p.kill()
        p.wait()
raw=(out/'raw.jsonl').open('x')
samples=(out/'pairs.jsonl').open('x')
rows=[]
observed=[]
def record(p,v,state,pair,order,warmup=None):
    meta=dict(profile="acceptance",state=state,planned_pairs=5,version=v,pair=pair,order=order,
        mode="plain",executor="native",protocol=plan["protocol"],input_kind=cfg['input_kind'],observer_digest=cfg['observer_digest'],
        commit=plan[v],initial_state_digest=cfg['initial_state_digest'][state],**cfg[v])
    if v=="candidate":
        meta.update(test_run=candidate["run"],candidate_digest=candidate["digest"])
    tic=time.monotonic_ns()
    try:
        print('native',file=p.stdin,flush=True)
        if not select.select([p.stdout],[],[],120)[0]:raise TimeoutError('120s exceeded')
        line=p.stdout.readline()
        with (out/(f"{state}_{pair}_{v}.stdout")).open('x') as f:
            f.write(line)
        if not line.startswith('{'):raise ValueError(f"worker terminated {p.poll()}: {line}")
        r=json.loads(line)
        print(json.dumps(dict(worker=p.pid,started_monotonic_ns=tic,received_monotonic_ns=time.monotonic_ns(),request=meta,row=r),sort_keys=True),file=raw,flush=True)
        meta.update(r)
        assert r['process']==str(p.pid)
        assert r['resources']==json.loads((d/'resources.json').read_text())['resources']
        assert r['input_digest']==cfg['input_digest'] and r['resource_digest']==cfg['resource_digest']
        assert 0 < r['observer_ns'] < r['elapsed_ns'] and 0 < r['post_run_digest_ns']
        assert r['ordered_signal_digest'] and r['ordered_trace_digest'] and r['trades']==87
        assert r['portfolios']==r['explanations']==120 and r['signal_count']>0
        assert r['output_digest']=='86ec90fae4d1e26b7bb1384e8eaa09200b47160522d8a08906ff8d17962cc375'
        assert r['rss_bytes']==r['peak_by_service']['engine'] and r['rss_bytes']>0
        if observed:
            for name in ('input_digest','output_digest','ordered_trace_digest','ordered_signal_digest','resource_digest','signal_count','evaluations'):
                assert r[name]==observed[0][name],name
        c=r['counters']
        assert c['ma_points']==(32934000 if v=='base' else 714000),c
        assert c['converted_bars']==(16728000 if v=='base' else 0)
        assert (c['fast_evals']>0)==(v=='candidate')
        observed.append(r)
        meta.update(sampling_complete=True,timed_out=False,oom=False,first_difference=None)
        if warmup:meta['warmup']=warmup
        cost=warmup['elapsed_ns'] if warmup else 0
        meta.update(warmup_ns=cost,elapsed_with_warmup_ns=r['elapsed_ns']+cost)
        rules.validate_sample(meta)
        print(state, pair, order, v, r['process'],r['elapsed_ns'],r['rss_bytes'],r['observer_ns'],flush=True)
    except Exception as exc:
        meta.update(ok=False,failures=[repr(exc)],sampling_complete=False,timed_out=isinstance(exc,TimeoutError))
        print(json.dumps(meta,sort_keys=True),file=samples,flush=True)
        raise
    if pair:
        rows.append(meta)
        print(json.dumps(meta,sort_keys=True),file=samples,flush=True)
    return meta
if phase=="calibrate":
    for i,v in enumerate(versions,1):
        with proc(v) as p:record(p,v,'cold',1,i)
    raw.close();samples.close()
    print("2 independent calibration workers OK")
    sys.exit(0)
for state in ('cold','warm'):
    with contextlib.ExitStack() as stack:
        warm={}
        if state=='warm':
            ps={v:stack.enter_context(proc(v)) for v in versions}
            for i,v in enumerate(versions,1):warm[v]=record(ps[v],v,state,0,i)
        for pair in range(1,6):
            for order,v in enumerate(versions if pair%2 else versions[::-1],1):
                if state=='cold':
                    with proc(v) as p:record(p,v,state,pair,order)
                else:record(ps[v],v,state,pair,order,warm.pop(v,None))
raw.close()
samples.close()
assert len(observed)==22
# Full eight-group validation is performed after sealing all workload plans.
assert len(rows)==20
groups=rules.pairs(rows,['v2'])
out={}
for (_,state),group in groups.items():
    stats={v:rules.summarize([r for r in group if r['version']==v]) for v in versions}
    ratio={name:stats['candidate'][name]/stats['base'][name] for name in ('elapsed_ns','rss_bytes','allocated_bytes','active_ns')}
    out[state]=dict(**stats,ratios=ratio,within_v2_limits=(ratio['elapsed_ns']<=(.70 if state=='cold' else 1.05) and ratio['rss_bytes']<=1.05))
    print(state,ratio,flush=True)
(d/phase/"summary.json").write_text(json.dumps(out,indent=2,sort_keys=True)+'\n')
assert all(x['within_v2_limits'] for x in out.values())

