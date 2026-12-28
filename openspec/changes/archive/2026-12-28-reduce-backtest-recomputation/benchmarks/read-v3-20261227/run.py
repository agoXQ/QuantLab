"""Synthetic, opt-in development trials. Use new output directories and databases."""
import contextlib, datetime, gzip, hashlib, json, os, re, subprocess, sys, time
from pathlib import Path
import replay_profile
BASE='0e16491f55694ee0b64c53e0c6fc9b7fefcc60b9'
HERE=Path(__file__).resolve().parent
C=os.environ['READ_CONTAINER']
SERVER=os.environ['READ_PG']
ROOT=Path(os.environ['READ_WORK'])
def sha(path):return hashlib.sha256(Path(path).read_bytes()).hexdigest()
def js(a):return json.dumps(a,ensure_ascii=False,separators=(',',':'),sort_keys=True)
def digest(a):return hashlib.sha256(js(a).encode()).hexdigest()
def log(*a): print(datetime.datetime.now().isoformat(timespec='seconds'),*a,flush=True)
def save(name,d):
 with (outdir/name).open('a') as f:print(js(d),file=f,flush=True)
def quote(layout):return {'stock':'v3bench','date':'v3day'}[layout]
@contextlib.contextmanager
def service(layout,w,s,v,without='',raw=False):
 global serial
 serial+=1
 name=f'rv3_{prefix}_{serial}'
 assert re.fullmatch('[a-z0-9_]{1,60}',name)
 subprocess.run(['docker','exec',C,'createdb','-U','postgres',name],check=True)
 cfg=ROOT/v
 source=cfg/'worker.test'
 env=dict(os.environ,PRESS_SIZE='5000',PRESS_FROM='2021-01-01',PRESS_TO='2025-12-31',PRESS_SHA=sha(HERE/'seed.sql'),GOMAXPROCS='6',GOMEMLIMIT='2600MiB',GOGC='100',REPLAY_STATE=s,REPLAY_WORKLOAD=w,REPLAY_VERSION='candidate',PRESS_QUOTES=SERVER+'/'+quote(layout)+'?sslmode=disable',MCP_TEST_DSN=SERVER+'/'+name+'?sslmode=disable',REPLAY_BENCH_WITHOUT=without,READ_RAW=str(int(raw)))
 cmd=[str(source),'-test.v','-test.run=^TestReplayServiceBench$','-test.timeout=240m']
 with subprocess.Popen(cmd,env=env,text=True,stdin=subprocess.PIPE,stdout=subprocess.PIPE,stderr=subprocess.STDOUT,bufsize=1) as p:
  try: yield name,p,layout,w,s,v,without,raw
  finally:
   p.stdin.close(); p.stdin=None
   tail,_=p.communicate(timeout=90)
   with (outdir/(name+'.log')).open('a') as f:f.write(tail.replace(SERVER,'[DSN]'))
   if p.returncode: raise RuntimeError(f'{name} worker failed with status {p.returncode}')
def measure(worker,pair,order):
 name,p,layout,w,s,v,without,raw=worker
 tag=name+'_'+str(pair)
 log('start',tag,layout,w,s,v,without,raw)
 meter=data=None
 before=monitor.dbio([quote(layout),name])
 print(pair,order,file=p.stdin,flush=True)
 with (outdir/(name+'.log')).open('a') as f:
  for line in p.stdout:
   if line.startswith('PRESS begin'):meter=monitor.start([p.pid])
   if line.startswith('PRESS readable'):data=meter.stop()
   f.write(line.replace(SERVER,'[DSN]'));f.flush()
   if line.startswith('REPLAY_SAMPLE '):
    r=json.loads(line[14:])
    break
  else:raise RuntimeError('missing row '+tag)
 assert data and r['binary_sha256']==sha(ROOT/v/'worker.test')
 r.update(monitor.finish(data,before,r))
 r["actual_input_digest"]=r["input_digest"]
 r["input_digest"]=digest([sha(HERE/'seed.sql'),w,5000,'2021-01-01','2025-12-31','price-test','none'])
 assert len(r['ordered_trace_digest'])==len(r['ordered_signal_digest'])==64
 peaks={'engine':r['rss_bytes']}
 if w!='ordinary':peaks['mcp']=r['rss_bytes']
 r.update(layout=layout,version=v,commit=BASE if v=='base' else (ROOT/v/'source.sha').read_text().strip(),artifact_manifest_digest=digest([v,r['binary_sha256']]),planned_pairs=pairs,input_kind='synthetic',initial_state_digest=digest([s,w,layout]),observer_digest=sha(__file__),timed_out=False,peak_by_service=peaks,shared_process=True,db_tag=tag,concurrency=1,without=without,raw_trial=raw)
 save('raw.jsonl',r)
 log('done',tag,round(r['elapsed_ns']/1e9,3),round(r['rss_bytes']/1048576,2),round(r['db_cpu_ns']/1e9,3),round(r['db_anon_peak']/1048576,2),r['temp_written_bytes'],r["output_digest"][:10],r['sampling_complete'])
 assert r["workload_size"]==5000 and all(r[f"slot_{i}_table_0"]==r[f"slot_{i}_table_3"]==1304 and r[f"slot_{i}_table_4"]==1 for i in range(r["reports"]))
 identity=tuple(r[k] for k in ['input_digest','output_digest','resource_digest','ordered_trace_digest','ordered_signal_digest','actual_input_digest'])
 if ref.setdefault(w,identity)!=identity:raise RuntimeError(('DIFFERENCE',tag,identity,ref[w]))
 return r
def paired(layout,w,s):
 with contextlib.ExitStack() as stack:
  live,warm={},{}
  if s=='warm':
   for v in ["base","candidate"]:
    live[v]=stack.enter_context(service(layout,w,s,v))
    warm[v]=measure(live[v],0,0)
  for pair in range(1,pairs+1):
   order=['base','candidate'] if pair%2 else ['candidate','base']
   for pos,v in enumerate(order,1):
    if s=='cold':
     with service(layout,w,s,v) as worker:r=measure(worker,pair,pos)
    else:
     r=measure(live[v],pair,pos)
     if pair==1:
      r["warmup"]=warm[v]
      r["warmup_ns"]=warm[v]["elapsed_ns"]
      r["elapsed_with_warmup_ns"]=r["elapsed_ns"]+r["warmup_ns"]
    save('pairs.jsonl',r)
 log("finished",layout,w,s)
if __name__=='__main__':
 prefix=sys.argv[1]
 assert re.fullmatch('[a-z0-9_]{1,30}',prefix)
 outdir=HERE/prefix
 outdir.mkdir(exist_ok=False)
 serial=0
 ref={}
 pairs=int(os.environ.get('READ_PAIRS','1'))
 with replay_profile.Monitor(C) as monitor:
  for trial in sys.argv[2:]:
   layout,w,v,*switch=trial.split('/')
   if v in ('warm','cold'):paired(layout,w,v)
   else:
    with service(layout,w,'cold',v,','.join(k for k in switch if k!='raw'),'raw' in switch) as worker:
     measure(worker,1,1 if v=='base' else 2)
 log('COMPLETE')

