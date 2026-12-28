"""Serial historical comparisons. The previous optimized version uses its real RPC."""
import contextlib,datetime,re,subprocess
import replay_history as hist,replay_profile,replay_bench as bench
from seal import *
def log(*args):print(datetime.datetime.now().isoformat(timespec="seconds"),*args,flush=True)
def append(name,r):
    with (out/name).open("a") as f:
        print(json.dumps(r,sort_keys=True,separators=(',',':'),allow_nan=False),file=f)
@contextlib.contextmanager
def worker(w,s,v):
    global serial
    serial+=1
    name=f'b4_{prefix}_{serial}'
    assert re.fullmatch('[a-z0-9_]{1,60}',name)
    subprocess.run(['docker','exec',container,'createdb','-U','press',name],check=True)
    cfg=q['workloads'][w]
    build=next(k for k,val in versions.items() if val==q[v])
    binary=tmp/build/'worker.test'
    assert sha(binary)==cfg[v]['binary_sha256']
    arm='base' if build=='start' else 'candidate'
    env=dict(os.environ,PRESS_CODES=str(source/'universe'),PRESS_SIZE='5166',PRESS_FROM='2021-01-01',
             PRESS_TO='2025-12-31',PRESS_QUALITY='strict',PRESS_PROFILE=q['profile'],
             PRESS_SHA=cfg['input_digest'],PRESS_ENV=cfg['resource_digest'],GOMAXPROCS='6',
             GOMEMLIMIT='2600MiB',GOGC='100',REPLAY_STATE=s,REPLAY_WORKLOAD=w,REPLAY_VERSION=arm,
             PRESS_QUOTES=pg+'/quotes?sslmode=disable',MCP_TEST_DSN=pg+'/'+name+'?sslmode=disable',
             REPLAY_BENCH_WITHOUT='',READ_RAW='0')
    cmd=[str(binary),'-test.v','-test.run=^TestReplayServiceBench$','-test.timeout=120m']
    with subprocess.Popen(cmd,env=env,text=True,stdin=subprocess.PIPE,stdout=subprocess.PIPE,stderr=subprocess.STDOUT,bufsize=1) as p:
        try:yield name,p,w,s,v,arm
        finally:
            p.stdin.close()
            p.stdin=None
            tail,_=p.communicate(timeout=90)
            with (out/(name+'.log')).open('a') as f:f.write(tail.replace(pg,'[DSN]'))
            if p.returncode:raise RuntimeError(f'{name} worker failed with status {p.returncode}')
def measure(worker,pair,order,pre=None):
    name,p,w,s,v,arm=worker
    tag=name+'_'+str(pair)
    cfg=q['workloads'][w]
    log('start',tag,w,s,v)
    meter=data=None
    before=monitor.dbio(['quotes',name])
    print(pair,order,file=p.stdin,flush=True)
    with (out/(name+'.log')).open('a',buffering=1) as f:
        for line in p.stdout:
            if line.startswith('PRESS begin'):meter=monitor.start([p.pid])
            if line.startswith('PRESS readable'):data=meter.stop()
            f.write(line.replace(pg,'[DSN]'))
            if line.startswith('REPLAY_SAMPLE '):
                r=json.loads(line[14:])
                break
        else:
            if meter and not data:meter.stop()
            raise RuntimeError('missing row '+tag)
    assert data and r['binary_sha256']==cfg[v]['binary_sha256'] and r['version']==arm
    r.update(monitor.finish(data,before,r))
    peaks={'engine':r['rss_bytes']}
    if w!='ordinary':peaks['mcp']=r['rss_bytes']
    r.update(worker_version=arm,version=v,commit=q[v],layout='historical',concurrency=1,
             mode='plain',protocol=q['protocol'],plan_digest=seal,history_manifest_digest=q['history_manifest_digest'],
             artifact_manifest_digest=cfg[v]['artifact_manifest_digest'],planned_pairs=cfg['pairs'][s],
             input_kind=cfg['input_kind'],initial_state_digest=cfg['initial_state_digest'][s],
             observer_digest=cfg['observer_digest'],timed_out=False,peak_by_service=peaks,shared_process=True,db_tag=tag)
    if v=='candidate':r.update(test_run=q['exports']['test']['run'],candidate_digest=q['exports']['test']['digest'])
    append('raw.jsonl',r)
    log('done',tag,round(r['elapsed_ns']/1e9,3),round(r['rss_bytes']/1048576,2),round(r['db_cpu_ns']/1e9,3),round(r['db_anon_peak']/1048576,2),r['temp_written_bytes'],r['output_digest'][:10],r['sampling_complete'])
    if pre is not None:
        assert s=='warm' and pair==1
        r.update(warmup=pre,warmup_ns=pre['elapsed_ns'],elapsed_with_warmup_ns=r['elapsed_ns']+pre['elapsed_ns'])
    assert r['effective_count']==r['workload_size']==5166 and r.get('excluded_count',0)==0
    assert r['actual_version']=='tdx-none-64e4a632'
    assert all(r[f"slot_{i}_table_0"]==r[f"slot_{i}_table_3"]==1212 and r[f"slot_{i}_table_4"]==1 for i in range(r["reports"]))
    for field,value in ref[w].items():
        if r[field]!=value:raise RuntimeError(('DIFFERENCE',tag,field,r[field],value))
    bench.validate_sample(r)
    bench.verify_evidence(r,w,v,{})
    bench.check_manifest([r],q,historical_increment=q['profile']=='diagnostic')
    return r
def group(w,s):
    with contextlib.ExitStack() as stack:
        live,warm={},{}
        if s=='warm':
            for v in bench.VERSIONS:
                live[v]=stack.enter_context(worker(w,s,v))
                warm[v]=measure(live[v],0,0)
        for pair in range(1,q['workloads'][w]['pairs'][s]+1):
            for order,v in enumerate(bench.VERSIONS if pair%2 else reversed(bench.VERSIONS),1):
                if s=='cold':
                    with worker(w,s,v) as task:r=measure(task,pair,order)
                else:r=measure(live[v],pair,order,warm[v] if pair==1 else None)
                append('pairs.jsonl',r)
    log("finished",w,s)
if __name__=='__main__':
    _,mode,prefix,*groups=sys.argv
    assert re.fullmatch('[a-z0-9_]{1,30}',prefix) and re.fullmatch('[a-z0-9_]{1,30}',mode)
    q=hist._ReviewedPlan(js(mode+'.json'),candidate)
    seal=_plan_digest=hist._plan_digest(q)
    assert ' '.join((mode,sha(mode+'.json'),seal)) in Path('sealed.log').read_text().splitlines()
    assert q['candidate']==candidate and q['history_manifest_digest']==sha('data.json')
    assert sha(source/'universe')==js('data.json')['pool']['pool_digest']
    for name,sig in js('observer.json')['files'].items():assert sha(name)==sig
    for name,sig in js('observer.json')['tools'].items():assert sha(test/'scripts'/name)==sig
    assert all(q['workloads'][k]['observer_digest']==sha('observer.json') for k in ('ordinary','research','batch'))
    pg=(tmp/'pg').read_text().strip()
    container=os.environ['PG4']
    assert '@127.0.0.1:' in pg and container=='ql-bt-approval-v4-20261228'
    assert subprocess.check_output(['docker','inspect','--format','{{.Id}}',container],text=True).strip()==Path('container.id').read_text().strip()
    out=Path(prefix)
    out.mkdir(exist_ok=False)
    serial=0
    ref=js('fingerprints.json')
    with replay_profile.Monitor(container,user='press') as monitor:
        for k in groups or ['ordinary/cold','ordinary/warm','research/cold','research/warm','batch/cold','batch/warm']:
            w,flag=k.split('/')
            if flag in bench.VERSIONS:
                with worker(w,'cold',flag) as task:measure(task,1,1 if flag=='base' else 2)
            else:group(w,flag)
    log("COMPLETE",prefix)
